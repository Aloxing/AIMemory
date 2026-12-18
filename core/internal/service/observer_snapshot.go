package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/pmezard/go-difflib/difflib"

	"aimemory/internal/app"
)

const (
	observerMaxBlobBytes int64 = 8 << 20
	observerMaxDiffBytes int64 = 2 << 20
)

var observerIgnoredDirectories = map[string]struct{}{
	".git": {}, ".hg": {}, ".svn": {},
	"node_modules": {}, "bower_components": {}, "pods": {},
	".next": {}, ".nuxt": {}, ".turbo": {}, ".cache": {}, ".parcel-cache": {},
	"dist": {}, "build": {}, "out": {}, "target": {},
	"coverage": {}, ".nyc_output": {}, ".gradle": {}, "deriveddata": {},
	"__pycache__": {}, ".pytest_cache": {}, ".mypy_cache": {}, ".tox": {},
	".venv": {}, "venv": {}, "site-packages": {},
}

// File-level snapshot manifest. File contents live in the content-addressed
// blob store under the AIMemory data directory; the manifest retains the path,
// size and digest of every captured file.
type observerManifest struct {
	Version   int                    `json:"version"`
	Root      string                 `json:"root"`
	CreatedAt string                 `json:"created_at"`
	Files     []observerManifestFile `json:"files"`
}

type observerManifestFile struct {
	Path          string `json:"path"`
	Size          int64  `json:"size"`
	SHA256        string `json:"sha256"`
	ContentStored bool   `json:"content_stored"`
}

type observerSnapshotInfo struct {
	ID           string
	ManifestPath string
	FileCount    int
	TotalBytes   int64
	Manifest     observerManifest
}

func (s *Service) observerDataDir() string {
	return filepath.Join(s.Store.DataDir, "observer")
}

func (s *Service) observerBlobPath(hash string) string {
	return filepath.Join(s.observerDataDir(), "blobs", hash[:2], hash)
}

func (s *Service) observerSnapshotRelativeDir(sessionID, turnID, phase string) string {
	return filepath.ToSlash(filepath.Join("observer", "sessions", sessionID, "turns", turnID, phase))
}

func (s *Service) observerSnapshotManifestRelative(sessionID, turnID, phase string) string {
	return filepath.ToSlash(filepath.Join(s.observerSnapshotRelativeDir(sessionID, turnID, phase), "manifest.json"))
}

func (s *Service) observerTurnEvidenceDir(sessionID, turnID string) string {
	return filepath.Join(s.Store.DataDir, "observer", "sessions", sessionID, "turns", turnID)
}

func observerIgnoredDirectory(name string) bool {
	_, ok := observerIgnoredDirectories[strings.ToLower(name)]
	return ok
}

func observerIgnoredFile(name string) bool {
	lower := strings.ToLower(name)
	if lower == ".ds_store" || lower == "thumbs.db" {
		return true
	}
	if lower == ".env" || strings.HasPrefix(lower, ".env.") {
		return true
	}
	for _, suffix := range []string{".pem", ".key", ".p12", ".pfx"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	for _, prefix := range []string{"id_rsa", "id_ed25519"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// observerTakeSnapshot captures a workspace without copying file contents more
// than once. Snapshot rows carry the generated snapshot ID; the manifest is
// stored in the per-turn directory and file contents are content-addressed
// under observer/blobs.
func (s *Service) observerTakeSnapshot(sessionID, turnID, phase, workspacePath string) (*observerSnapshotInfo, error) {
	root, err := filepath.Abs(workspacePath)
	if err != nil {
		return nil, validation("workspace_path", "无法解析工作区路径")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, validation("workspace_path", "工作区目录不存在或不可读")
	}
	if !info.IsDir() {
		return nil, validation("workspace_path", "workspace_path 必须是目录")
	}
	if err := os.MkdirAll(filepath.Join(s.observerDataDir(), "blobs"), 0o700); err != nil {
		return nil, err
	}

	files := []observerManifestFile{}
	var totalBytes int64
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && observerIgnoredDirectory(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || observerIgnoredFile(entry.Name()) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fileInfo, err := entry.Info()
		if err != nil {
			return err
		}
		hash, contentStored, err := s.observerHashAndStoreFile(path, fileInfo.Size())
		if err != nil {
			return fmt.Errorf("snapshot %s: %w", filepath.ToSlash(rel), err)
		}
		files = append(files, observerManifestFile{
			Path:          filepath.ToSlash(rel),
			Size:          fileInfo.Size(),
			SHA256:        hash,
			ContentStored: contentStored,
		})
		totalBytes += fileInfo.Size()
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })

	manifest := observerManifest{Version: 1, Root: root, CreatedAt: app.Now(), Files: files}
	manifestRel := s.observerSnapshotManifestRelative(sessionID, turnID, phase)
	manifestAbs := filepath.Join(s.Store.DataDir, filepath.FromSlash(manifestRel))
	if err := os.MkdirAll(filepath.Dir(manifestAbs), 0o700); err != nil {
		return nil, err
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(manifestAbs, encoded, 0o600); err != nil {
		return nil, err
	}
	return &observerSnapshotInfo{
		ID:           app.NewID("snp"),
		ManifestPath: manifestRel,
		FileCount:    len(files),
		TotalBytes:   totalBytes,
		Manifest:     manifest,
	}, nil
}

func (s *Service) observerHashAndStoreFile(path string, size int64) (string, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer file.Close()

	h := sha256.New()
	if size > observerMaxBlobBytes {
		if _, err := io.Copy(h, file); err != nil {
			return "", false, err
		}
		return hex.EncodeToString(h.Sum(nil)), false, nil
	}

	tempDir := filepath.Join(s.observerDataDir(), "blobs")
	temp, err := os.CreateTemp(tempDir, ".ingest-*")
	if err != nil {
		return "", false, err
	}
	tempPath := temp.Name()
	defer func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}()
	if _, err := io.Copy(io.MultiWriter(h, temp), file); err != nil {
		return "", false, err
	}
	hash := hex.EncodeToString(h.Sum(nil))
	if err := temp.Close(); err != nil {
		return "", false, err
	}
	blobPath := s.observerBlobPath(hash)
	if _, err := os.Stat(blobPath); err == nil {
		return hash, true, nil
	} else if !os.IsNotExist(err) {
		return "", false, err
	}
	if err := os.MkdirAll(filepath.Dir(blobPath), 0o700); err != nil {
		return "", false, err
	}
	if err := os.Rename(tempPath, blobPath); err != nil {
		return "", false, err
	}
	tempPath = ""
	return hash, true, nil
}

func (s *Service) observerLoadManifest(relativePath string) (*observerManifest, error) {
	path := filepath.Join(s.Store.DataDir, filepath.FromSlash(relativePath))
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var manifest observerManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	return &manifest, nil
}

func (s *Service) observerReadBlob(hash string) ([]byte, error) {
	return os.ReadFile(s.observerBlobPath(hash))
}

func observerIsText(data []byte) bool {
	return utf8.Valid(data) && bytes.IndexByte(data, 0) < 0
}

func observerManifestMap(manifest *observerManifest) map[string]observerManifestFile {
	out := make(map[string]observerManifestFile, len(manifest.Files))
	for _, file := range manifest.Files {
		out[file.Path] = file
	}
	return out
}

func observerFileChangesSummary(before, after *observerManifest) []ObserverFileChange {
	beforeFiles := observerManifestMap(before)
	afterFiles := observerManifestMap(after)
	paths := make([]string, 0, len(beforeFiles)+len(afterFiles))
	seen := map[string]bool{}
	for path := range beforeFiles {
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	for path := range afterFiles {
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	changes := []ObserverFileChange{}
	for _, path := range paths {
		beforeFile, hasBefore := beforeFiles[path]
		afterFile, hasAfter := afterFiles[path]
		switch {
		case !hasBefore && hasAfter:
			changes = append(changes, ObserverFileChange{
				Path: path, Status: "added", AfterSize: afterFile.Size, AfterHash: afterFile.SHA256,
			})
		case hasBefore && !hasAfter:
			changes = append(changes, ObserverFileChange{
				Path: path, Status: "deleted", BeforeSize: beforeFile.Size, BeforeHash: beforeFile.SHA256,
			})
		case hasBefore && hasAfter && (beforeFile.SHA256 != afterFile.SHA256 || beforeFile.Size != afterFile.Size):
			changes = append(changes, ObserverFileChange{
				Path: path, Status: "modified",
				BeforeSize: beforeFile.Size, AfterSize: afterFile.Size,
				BeforeHash: beforeFile.SHA256, AfterHash: afterFile.SHA256,
			})
		}
	}
	return changes
}

func (s *Service) observerApplyTextDiffs(sessionID, turnID string, before, after *observerManifest) ([]ObserverFileChange, error) {
	changes := observerFileChangesSummary(before, after)
	beforeFiles := observerManifestMap(before)
	afterFiles := observerManifestMap(after)
	patches := []string{}
	for i := range changes {
		change := &changes[i]
		oldFile, hasOld := beforeFiles[change.Path]
		newFile, hasNew := afterFiles[change.Path]
		diffSize := int64(0)
		if hasOld {
			diffSize += oldFile.Size
		}
		if hasNew {
			diffSize += newFile.Size
		}
		if diffSize > observerMaxDiffBytes {
			continue
		}
		if (hasOld && !oldFile.ContentStored) || (hasNew && !newFile.ContentStored) {
			continue
		}
		oldContent := []byte{}
		newContent := []byte{}
		var err error
		if hasOld {
			oldContent, err = s.observerReadBlob(oldFile.SHA256)
			if err != nil {
				return nil, err
			}
		}
		if hasNew {
			newContent, err = s.observerReadBlob(newFile.SHA256)
			if err != nil {
				return nil, err
			}
		}
		if !observerIsText(oldContent) || !observerIsText(newContent) {
			continue
		}
		oldLines := splitObserverLines(string(oldContent))
		newLines := splitObserverLines(string(newContent))
		matcher := newObserverMatcher(oldLines, newLines)
		added, removed, patch := observerLineDiff(oldLines, newLines, matcher, change.Path)
		change.AddedLines = added
		change.RemovedLines = removed
		change.DiffAvailable = true
		if patch != "" {
			patches = append(patches, patch)
		}
	}
	if len(patches) > 0 {
		patchPath := filepath.Join(s.observerTurnEvidenceDir(sessionID, turnID), "diff.patch")
		if err := os.MkdirAll(filepath.Dir(patchPath), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(patchPath, []byte(strings.Join(patches, "\n")), 0o600); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

func splitObserverLines(s string) []string {
	return difflib.SplitLines(s)
}

func newObserverMatcher(a, b []string) *difflib.SequenceMatcher {
	return difflib.NewMatcher(a, b)
}

func observerLineDiff(oldLines, newLines []string, matcher *difflib.SequenceMatcher, path string) (int, int, string) {
	added, removed := 0, 0
	for _, op := range matcher.GetOpCodes() {
		switch op.Tag {
		case 'r':
			removed += op.I2 - op.I1
			added += op.J2 - op.J1
		case 'd':
			removed += op.I2 - op.I1
		case 'i':
			added += op.J2 - op.J1
		}
	}
	patch, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
		A:        oldLines,
		B:        newLines,
		FromFile: "a/" + path,
		ToFile:   "b/" + path,
		Context:  3,
	})
	if err != nil {
		return added, removed, ""
	}
	return added, removed, patch
}
