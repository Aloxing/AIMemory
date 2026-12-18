package service

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aimemory/internal/app"
)

type MaintenanceResult struct {
	Action                           string           `json:"action"`
	Message                          string           `json:"message"`
	FilesRemoved                     int              `json:"files_removed"`
	BytesFreed                       int64            `json:"bytes_freed"`
	OrphanFilesRemoved               int              `json:"orphan_files_removed"`
	OrphanBytesRemoved               int64            `json:"orphan_bytes_removed"`
	TempFilesRemoved                 int              `json:"temp_files_removed"`
	TempBytesRemoved                 int64            `json:"temp_bytes_removed"`
	RecordsDeleted                   int64            `json:"records_deleted"`
	DeletedByTable                   map[string]int64 `json:"deleted_by_table,omitempty"`
	ModelProxyConversationsCompacted int64            `json:"model_proxy_conversations_compacted,omitempty"`
	ModelProxyAttachmentsRemoved     int64            `json:"model_proxy_attachments_removed,omitempty"`
	ModelProxyRecordedBytesFreed     int64            `json:"model_proxy_recorded_bytes_freed,omitempty"`
	ModelProxyRecordedBytesAfter     int64            `json:"model_proxy_recorded_bytes_after,omitempty"`
	Vacuumed                         bool             `json:"vacuumed"`
	DatabaseBytesBefore              int64            `json:"database_bytes_before"`
	DatabaseBytesAfter               int64            `json:"database_bytes_after"`
	WALBytesBefore                   int64            `json:"wal_bytes_before"`
	WALBytesAfter                    int64            `json:"wal_bytes_after"`
	FinishedAt                       string           `json:"finished_at"`
	Warnings                         []string         `json:"warnings,omitempty"`
}

const maintenanceFileGrace = 10 * time.Minute

var clearBusinessDataTables = []string{
	"observer_actions", "observer_turns", "observer_snapshots", "observer_sessions",
	"tool_execution_logs", "tool_results", "tool_calls",
	"usage_records", "stream_events", "reasoning_records", "model_requests", "model_responses", "model_runs",
	"canonical_items", "messages_fts", "message_parts", "messages", "conversation_tags", "conversations",
	"knowledge_versions", "knowledge_relations", "knowledge_nodes",
	"context_sources", "context_snapshots",
	"project_documents", "project_decisions", "project_tasks", "projects",
	"attachments",
	"api_request_logs", "api_access_logs",
}

func (s *Service) CleanCache(_ context.Context) (MaintenanceResult, error) {
	result := MaintenanceResult{Action: "cleanup_cache", Message: "缓存目录已清理", FinishedAt: app.Now()}
	files, bytes, warnings, err := removeDirectoryContents(filepath.Join(s.Store.DataDir, "cache"))
	if err != nil {
		return result, err
	}
	result.FilesRemoved = files
	result.BytesFreed = bytes
	result.Warnings = warnings
	if len(warnings) > 0 {
		result.Message = "缓存目录已清理（部分文件未能删除）"
	}
	return result, nil
}

func (s *Service) CleanJunk(ctx context.Context) (MaintenanceResult, error) {
	result := MaintenanceResult{Action: "cleanup_junk", Message: "垃圾清理完成", FinishedAt: app.Now()}
	var runs []struct {
		ID string `db:"id"`
	}
	if err := s.DB().SelectContext(ctx, &runs, `SELECT id FROM model_runs`); err != nil {
		return result, err
	}
	runIDs := make(map[string]bool, len(runs))
	for _, run := range runs {
		runIDs[run.ID] = true
	}
	var attachments []struct {
		StoragePath string `db:"storage_path"`
	}
	if err := s.DB().SelectContext(ctx, &attachments, `SELECT storage_path FROM attachments`); err != nil {
		return result, err
	}
	attachmentPaths := make(map[string]bool, len(attachments))
	for _, attachment := range attachments {
		attachmentPaths[filepath.ToSlash(filepath.Clean(attachment.StoragePath))] = true
	}
	removed := make(map[string]bool)
	dataDir := s.Store.DataDir

	orphanFiles, orphanBytes, warnings := s.removeOrphanRawFiles(filepath.Join(dataDir, "raw"), runIDs, removed)
	result.OrphanFilesRemoved += orphanFiles
	result.OrphanBytesRemoved += orphanBytes
	result.Warnings = append(result.Warnings, warnings...)

	files, bytes, warnings := s.removeOrphanAttachments(filepath.Join(dataDir, "attachments"), attachmentPaths, removed)
	result.OrphanFilesRemoved += files
	result.OrphanBytesRemoved += bytes
	result.Warnings = append(result.Warnings, warnings...)

	tempFiles, tempBytes, warnings := s.removeStaleTempFiles(dataDir, removed)
	result.TempFilesRemoved = tempFiles
	result.TempBytesRemoved = tempBytes
	result.Warnings = append(result.Warnings, warnings...)
	result.FilesRemoved = result.OrphanFilesRemoved + result.TempFilesRemoved
	result.BytesFreed = result.OrphanBytesRemoved + result.TempBytesRemoved

	vacuumed, dbBefore, dbAfter, walBefore, walAfter, warnings := s.vacuumDatabase(ctx, warnings)
	result.Vacuumed = vacuumed
	result.DatabaseBytesBefore = dbBefore
	result.DatabaseBytesAfter = dbAfter
	result.WALBytesBefore = walBefore
	result.WALBytesAfter = walAfter
	result.Warnings = warnings
	result.FinishedAt = app.Now()
	return result, nil
}

// PruneModelProxyRecords enforces the configured model-proxy retention policy
// and then compacts the database so deleted payload pages are returned to the
// filesystem.
func (s *Service) PruneModelProxyRecords(ctx context.Context) (MaintenanceResult, error) {
	result := MaintenanceResult{Action: "prune_model_proxy", Message: "模型代理记录已清理", FinishedAt: app.Now()}
	if attachments, err := s.PurgeModelProxyAttachments(ctx); err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("清理模型代理附件失败: %v", err))
	} else {
		result.ModelProxyAttachmentsRemoved = attachments.AttachmentsRemoved
		result.FilesRemoved += attachments.FilesRemoved
		result.BytesFreed += attachments.FileBytesFreed
		result.Warnings = append(result.Warnings, attachments.Warnings...)
	}
	retention, err := s.EnforceModelProxyRetention(ctx)
	if err != nil {
		return result, err
	}
	result.RecordsDeleted = retention.RowsDeleted
	result.DeletedByTable = retention.DeletedByTable
	result.ModelProxyConversationsCompacted = retention.ConversationsCompacted
	result.ModelProxyRecordedBytesFreed = retention.BytesFreed
	result.ModelProxyRecordedBytesAfter = retention.TotalBytesAfter
	result.FilesRemoved += retention.FilesDeleted
	result.BytesFreed += retention.FileBytesFreed
	result.Warnings = append(result.Warnings, retention.Warnings...)

	vacuumed, dbBefore, dbAfter, walBefore, walAfter, warnings := s.vacuumDatabase(ctx, result.Warnings)
	result.Vacuumed = vacuumed
	result.DatabaseBytesBefore = dbBefore
	result.DatabaseBytesAfter = dbAfter
	result.WALBytesBefore = walBefore
	result.WALBytesAfter = walAfter
	result.Warnings = warnings
	result.FinishedAt = app.Now()
	if retention.ConversationsCompacted == 0 && retention.RowsDeleted == 0 && result.ModelProxyAttachmentsRemoved == 0 {
		result.Message = "模型代理记录未超过保留上限，已压缩数据库"
	} else {
		result.Message = "模型代理记录内容已清理并压缩数据库，历史用量统计已保留"
	}
	return result, nil
}

// CompactDatabase checkpoints the WAL and runs VACUUM to return free SQLite
// pages to the filesystem.
func (s *Service) CompactDatabase(ctx context.Context) MaintenanceResult {
	result := MaintenanceResult{Action: "compact_database", Message: "数据库已压缩", FinishedAt: app.Now()}
	vacuumed, dbBefore, dbAfter, walBefore, walAfter, warnings := s.vacuumDatabase(ctx, nil)
	result.Vacuumed = vacuumed
	result.DatabaseBytesBefore = dbBefore
	result.DatabaseBytesAfter = dbAfter
	result.WALBytesBefore = walBefore
	result.WALBytesAfter = walAfter
	result.Warnings = warnings
	return result
}

func (s *Service) ClearBusinessData(ctx context.Context) (MaintenanceResult, error) {
	result := MaintenanceResult{Action: "clear_data", Message: "业务数据已清除", FinishedAt: app.Now()}
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	deletedByTable := map[string]int64{}
	var total int64
	for _, table := range clearBusinessDataTables {
		execResult, err := tx.ExecContext(ctx, "DELETE FROM `"+table+"`")
		if err != nil {
			return result, fmt.Errorf("清除 %s 失败: %w", table, err)
		}
		count, _ := execResult.RowsAffected()
		if count > 0 {
			deletedByTable[table] = count
			total += count
		}
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	result.RecordsDeleted = total
	result.DeletedByTable = deletedByTable

	for _, dir := range []string{"attachments", filepath.Join("exports", "conversations"), filepath.Join("exports", "projects"), "observer"} {
		files, bytes, warnings, err := removeDirectoryContents(filepath.Join(s.Store.DataDir, dir))
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("读取 %s 失败: %v", dir, err))
			continue
		}
		result.FilesRemoved += files
		result.BytesFreed += bytes
		result.Warnings = append(result.Warnings, warnings...)
	}
	for _, dir := range []string{"raw"} {
		files, bytes, warnings, err := removeDirectoryContents(filepath.Join(s.Store.DataDir, dir))
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("读取 %s 失败: %v", dir, err))
			continue
		}
		result.FilesRemoved += files
		result.BytesFreed += bytes
		result.Warnings = append(result.Warnings, warnings...)
	}
	vacuumed, dbBefore, dbAfter, walBefore, walAfter, warnings := s.vacuumDatabase(ctx, result.Warnings)
	result.Vacuumed = vacuumed
	result.DatabaseBytesBefore = dbBefore
	result.DatabaseBytesAfter = dbAfter
	result.WALBytesBefore = walBefore
	result.WALBytesAfter = walAfter
	result.Warnings = warnings
	result.FinishedAt = app.Now()
	return result, nil
}

func removeDirectoryContents(dir string) (files int, bytes int64, warnings []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, 0, nil, nil
		}
		return 0, 0, nil, err
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		count, size, countErr := countTree(path)
		if countErr != nil {
			warnings = append(warnings, fmt.Sprintf("统计 %s 失败: %v", entry.Name(), countErr))
			continue
		}
		if removeErr := os.RemoveAll(path); removeErr != nil {
			warnings = append(warnings, fmt.Sprintf("删除 %s 失败: %v", entry.Name(), removeErr))
			continue
		}
		files += count
		bytes += size
	}
	return files, bytes, warnings, nil
}

func countTree(path string) (int, int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, 0, err
	}
	if info.Mode().IsRegular() {
		return 1, info.Size(), nil
	}
	if !info.IsDir() {
		return 0, 0, nil
	}
	var files int
	var bytes int64
	err = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		if info.Mode().IsRegular() {
			files++
			bytes += info.Size()
		}
		return nil
	})
	return files, bytes, err
}

func (s *Service) removeOrphanRawFiles(rawDir string, runIDs map[string]bool, removed map[string]bool) (int, int64, []string) {
	var files int
	var bytes int64
	var warnings []string
	_ = filepath.WalkDir(rawDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if !os.IsNotExist(walkErr) {
				warnings = append(warnings, fmt.Sprintf("扫描 raw 失败: %v", walkErr))
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("读取 %s 失败: %v", path, err))
			return nil
		}
		if time.Since(info.ModTime()) < maintenanceFileGrace {
			return nil
		}
		id := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if runIDs[id] {
			return nil
		}
		if err := os.Remove(path); err != nil {
			warnings = append(warnings, fmt.Sprintf("删除 %s 失败: %v", path, err))
			return nil
		}
		removed[path] = true
		files++
		bytes += info.Size()
		return nil
	})
	return files, bytes, warnings
}

func (s *Service) removeOrphanAttachments(dir string, referenced map[string]bool, removed map[string]bool) (int, int64, []string) {
	var files int
	var bytes int64
	var warnings []string
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if !os.IsNotExist(walkErr) {
				warnings = append(warnings, fmt.Sprintf("扫描 attachments 失败: %v", walkErr))
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("读取 %s 失败: %v", path, err))
			return nil
		}
		if time.Since(info.ModTime()) < maintenanceFileGrace {
			return nil
		}
		rel, err := filepath.Rel(s.Store.DataDir, path)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("解析附件路径失败: %v", err))
			return nil
		}
		if referenced[filepath.ToSlash(rel)] {
			return nil
		}
		if err := os.Remove(path); err != nil {
			warnings = append(warnings, fmt.Sprintf("删除 %s 失败: %v", path, err))
			return nil
		}
		removed[path] = true
		files++
		bytes += info.Size()
		return nil
	})
	return files, bytes, warnings
}

func (s *Service) removeStaleTempFiles(dataDir string, removed map[string]bool) (int, int64, []string) {
	var files int
	var bytes int64
	var warnings []string
	_ = filepath.WalkDir(dataDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if !os.IsNotExist(walkErr) {
				warnings = append(warnings, fmt.Sprintf("扫描临时文件失败: %v", walkErr))
			}
			return nil
		}
		if entry.IsDir() {
			if path != dataDir && entry.Name() == "database" {
				return fs.SkipDir
			}
			return nil
		}
		if removed[path] || !isMaintenanceTempFile(entry.Name()) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("读取 %s 失败: %v", path, err))
			return nil
		}
		if time.Since(info.ModTime()) < maintenanceFileGrace {
			return nil
		}
		if err := os.Remove(path); err != nil {
			warnings = append(warnings, fmt.Sprintf("删除 %s 失败: %v", path, err))
			return nil
		}
		files++
		bytes += info.Size()
		return nil
	})
	return files, bytes, warnings
}

func isMaintenanceTempFile(name string) bool {
	if strings.HasPrefix(name, ".ingest-") {
		return true
	}
	for _, suffix := range []string{".tmp", ".part", ".partial"} {
		if strings.HasSuffix(strings.ToLower(name), suffix) {
			return true
		}
	}
	return false
}

func (s *Service) vacuumDatabase(ctx context.Context, warnings []string) (bool, int64, int64, int64, int64, []string) {
	dbBefore := fileSize(s.Store.DBPath)
	walBefore := fileSize(s.Store.DBPath + "-wal")
	if _, err := s.DB().ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		warnings = append(warnings, fmt.Sprintf("WAL checkpoint 失败: %v", err))
	}
	vacuumed := true
	if _, err := s.DB().ExecContext(ctx, `VACUUM`); err != nil {
		vacuumed = false
		warnings = append(warnings, fmt.Sprintf("VACUUM 失败: %v", err))
	}
	if _, err := s.DB().ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		warnings = append(warnings, fmt.Sprintf("WAL checkpoint 失败: %v", err))
	}
	_, _ = s.DB().ExecContext(ctx, `PRAGMA optimize`)
	return vacuumed, dbBefore, fileSize(s.Store.DBPath), walBefore, fileSize(s.Store.DBPath + "-wal"), warnings
}
