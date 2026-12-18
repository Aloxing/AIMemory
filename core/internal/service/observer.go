package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"aimemory/internal/app"
)

const (
	observerStatusOpen     = "open"
	observerStatusFinished = "finished"
)

var observerActionKinds = map[string]struct{}{
	"command": {}, "test": {}, "api": {}, "git": {}, "other": {},
}

// ObserverBeginInput starts one observed user turn on an observation session.
type ObserverBeginInput struct {
	ProjectID      string `json:"project_id"`
	ConversationID string `json:"conversation_id,omitempty"`
	SessionID      string `json:"session_id,omitempty"`
	WorkspacePath  string `json:"workspace_path"`
	UserMessage    string `json:"user_message"`
}

type ObserverBeginResult struct {
	SessionID        string `json:"session_id"`
	TurnID           string `json:"turn_id"`
	TurnIndex        int    `json:"turn_index"`
	ConversationID   string `json:"conversation_id,omitempty"`
	WorkspacePath    string `json:"workspace_path"`
	BeforeSnapshotID string `json:"before_snapshot_id"`
	FileCount        int    `json:"file_count"`
	TotalBytes       int64  `json:"total_bytes"`
}

type ObserverActionInput struct {
	ProjectID string       `json:"project_id"`
	TurnID    string       `json:"turn_id"`
	Kind      string       `json:"kind"`
	Summary   string       `json:"summary"`
	Target    string       `json:"target,omitempty"`
	Command   string       `json:"command,omitempty"`
	Detail    string       `json:"detail,omitempty"`
	Result    string       `json:"result,omitempty"`
	Evidence  string       `json:"evidence,omitempty"`
	Metadata  RawJSONInput `json:"metadata,omitempty"`
}

type ObserverFinishInput struct {
	ProjectID       string `json:"project_id"`
	TurnID          string `json:"turn_id"`
	AssistantAnswer string `json:"assistant_answer"`
	Summary         string `json:"summary"`
	Verification    string `json:"verification,omitempty"`
	Limitations     string `json:"limitations,omitempty"`
}

type ObserverListInput struct {
	ProjectID      string
	SessionID      string
	ConversationID string
	Limit          int
}

// ObserverFileChange is the structured snapshot comparison for one file.
type ObserverFileChange struct {
	Path          string `json:"path"`
	Status        string `json:"status"`
	BeforeSize    int64  `json:"before_size,omitempty"`
	AfterSize     int64  `json:"after_size,omitempty"`
	BeforeHash    string `json:"before_hash,omitempty"`
	AfterHash     string `json:"after_hash,omitempty"`
	AddedLines    int    `json:"added_lines"`
	RemovedLines  int    `json:"removed_lines"`
	DiffAvailable bool   `json:"diff_available"`
}

// ObserverAction is one explicitly reported non-file operation inside a turn.
type ObserverAction struct {
	ID        string      `db:"id" json:"id"`
	TurnID    string      `db:"turn_id" json:"turn_id"`
	Kind      string      `db:"kind" json:"kind"`
	Summary   string      `db:"summary" json:"summary"`
	Target    string      `db:"target" json:"target,omitempty"`
	Command   string      `db:"command" json:"command,omitempty"`
	Detail    string      `db:"detail" json:"detail,omitempty"`
	Result    string      `db:"result" json:"result,omitempty"`
	Evidence  string      `db:"evidence" json:"evidence,omitempty"`
	Metadata  app.RawJSON `db:"metadata" json:"metadata"`
	Sequence  int         `db:"sequence" json:"sequence"`
	CreatedAt string      `db:"created_at" json:"created_at"`
}

// ObserverTurnRecord is the compact per-turn record returned by the observer
// tools. It includes the user/assistant text, the observer narrative, the
// file-change summary and all explicitly recorded actions.
type ObserverTurnRecord struct {
	ID               string               `json:"id"`
	SessionID        string               `json:"session_id"`
	ProjectID        string               `json:"project_id"`
	ConversationID   string               `json:"conversation_id,omitempty"`
	TurnIndex        int                  `json:"turn_index"`
	UserMessage      string               `json:"user_message"`
	AssistantAnswer  string               `json:"assistant_answer"`
	Summary          string               `json:"summary"`
	Verification     string               `json:"verification,omitempty"`
	Limitations      string               `json:"limitations,omitempty"`
	Status           string               `json:"status"`
	BeforeSnapshotID string               `json:"before_snapshot_id,omitempty"`
	AfterSnapshotID  string               `json:"after_snapshot_id,omitempty"`
	FileChanges      []ObserverFileChange `json:"file_changes"`
	Actions          []ObserverAction     `json:"actions"`
	EvidenceDir      string               `json:"evidence_dir,omitempty"`
	CreatedAt        string               `json:"created_at"`
	FinishedAt       string               `json:"finished_at,omitempty"`
}

type observerSessionRow struct {
	ID             string  `db:"id"`
	ProjectID      string  `db:"project_id"`
	ConversationID *string `db:"conversation_id"`
	WorkspacePath  string  `db:"workspace_path"`
	CreatedAt      string  `db:"created_at"`
	UpdatedAt      string  `db:"updated_at"`
}

type observerTurnRow struct {
	ID               string  `db:"id"`
	SessionID        string  `db:"session_id"`
	ProjectID        string  `db:"project_id"`
	ConversationID   *string `db:"conversation_id"`
	TurnIndex        int     `db:"turn_index"`
	UserMessage      string  `db:"user_message"`
	AssistantAnswer  string  `db:"assistant_answer"`
	Summary          string  `db:"summary"`
	Verification     string  `db:"verification"`
	Limitations      string  `db:"limitations"`
	Status           string  `db:"status"`
	BeforeSnapshotID *string `db:"before_snapshot_id"`
	AfterSnapshotID  *string `db:"after_snapshot_id"`
	ChangesJSON      string  `db:"changes_json"`
	CreatedAt        string  `db:"created_at"`
	FinishedAt       *string `db:"finished_at"`
}

type observerSnapshotRow struct {
	ID           string `db:"id"`
	SessionID    string `db:"session_id"`
	TurnID       string `db:"turn_id"`
	Phase        string `db:"phase"`
	ManifestPath string `db:"manifest_path"`
	FileCount    int    `db:"file_count"`
	TotalBytes   int64  `db:"total_bytes"`
	CreatedAt    string `db:"created_at"`
}

func (s *Service) loadObserverSession(ctx context.Context, id string) (*observerSessionRow, error) {
	var row observerSessionRow
	if err := s.DB().GetContext(ctx, &row, `SELECT * FROM observer_sessions WHERE id = ?`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

func (s *Service) loadObserverTurn(ctx context.Context, id string) (*observerTurnRow, error) {
	var row observerTurnRow
	if err := s.DB().GetContext(ctx, &row, `SELECT * FROM observer_turns WHERE id = ?`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

func (s *Service) loadObserverSnapshot(ctx context.Context, id string) (*observerSnapshotRow, error) {
	var row observerSnapshotRow
	if err := s.DB().GetContext(ctx, &row, `SELECT * FROM observer_snapshots WHERE id = ?`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

func (s *Service) observerActions(ctx context.Context, turnID string) ([]ObserverAction, error) {
	rows := []ObserverAction{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM observer_actions WHERE turn_id = ? ORDER BY sequence ASC`, turnID); err != nil {
		return nil, err
	}
	return rows, nil
}

func parseObserverChanges(raw string) ([]ObserverFileChange, error) {
	if strings.TrimSpace(raw) == "" {
		return []ObserverFileChange{}, nil
	}
	changes := []ObserverFileChange{}
	if err := json.Unmarshal([]byte(raw), &changes); err != nil {
		return nil, err
	}
	if changes == nil {
		changes = []ObserverFileChange{}
	}
	return changes, nil
}

func observerString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Service) observerTurnRecord(ctx context.Context, row *observerTurnRow) (*ObserverTurnRecord, error) {
	changes, err := parseObserverChanges(row.ChangesJSON)
	if err != nil {
		return nil, err
	}
	actions, err := s.observerActions(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	record := &ObserverTurnRecord{
		ID: row.ID, SessionID: row.SessionID, ProjectID: row.ProjectID,
		ConversationID: observerString(row.ConversationID),
		TurnIndex:      row.TurnIndex, UserMessage: row.UserMessage, AssistantAnswer: row.AssistantAnswer,
		Summary: row.Summary, Verification: row.Verification, Limitations: row.Limitations,
		Status: row.Status, BeforeSnapshotID: observerString(row.BeforeSnapshotID),
		AfterSnapshotID: observerString(row.AfterSnapshotID), FileChanges: changes, Actions: actions,
		EvidenceDir: s.observerTurnEvidenceDir(row.SessionID, row.ID),
		CreatedAt:   row.CreatedAt, FinishedAt: observerString(row.FinishedAt),
	}
	return record, nil
}

func (s *Service) requireProjectRecord(ctx context.Context, projectID string) error {
	if _, err := s.GetProject(ctx, projectID); err != nil {
		if IsNotFound(err) {
			return validation("project_id", "项目不存在")
		}
		return err
	}
	return nil
}

func (s *Service) validatedConversationForProject(ctx context.Context, projectID, conversationID string) error {
	if conversationID == "" {
		return nil
	}
	conv, err := s.GetConversation(ctx, conversationID)
	if err != nil {
		return err
	}
	if conv.ProjectID == nil || strings.TrimSpace(*conv.ProjectID) == "" {
		return validation("conversation_id", "该对话尚未关联项目，不能绑定到观察会话")
	}
	if *conv.ProjectID != projectID {
		return validation("conversation_id", "conversation_id 与 project_id 不一致")
	}
	return nil
}

// ObserverBeginTurn creates/continues an observation session and takes the
// before snapshot for the new user turn.
func (s *Service) ObserverBeginTurn(ctx context.Context, in ObserverBeginInput) (*ObserverBeginResult, error) {
	projectID := strings.TrimSpace(in.ProjectID)
	if projectID == "" {
		return nil, validation("project_id", "project_id 不能为空")
	}
	if err := s.requireProjectRecord(ctx, projectID); err != nil {
		return nil, err
	}
	workspace := strings.TrimSpace(in.WorkspacePath)
	if workspace == "" {
		return nil, validation("workspace_path", "workspace_path 不能为空")
	}
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, validation("workspace_path", "无法解析 workspace_path")
	}
	if strings.TrimSpace(in.UserMessage) == "" {
		return nil, validation("user_message", "user_message 不能为空")
	}
	conversationID := strings.TrimSpace(in.ConversationID)
	if err := s.validatedConversationForProject(ctx, projectID, conversationID); err != nil {
		return nil, err
	}

	sessionID := strings.TrimSpace(in.SessionID)
	newSession := sessionID == ""
	var session *observerSessionRow
	if newSession {
		sessionID = app.NewID("obs")
	} else {
		session, err = s.loadObserverSession(ctx, sessionID)
		if err != nil {
			if IsNotFound(err) {
				return nil, validation("session_id", "观察会话不存在")
			}
			return nil, err
		}
		if session.ProjectID != projectID {
			return nil, validation("session_id", "观察会话不属于指定项目")
		}
		if filepath.Clean(session.WorkspacePath) != filepath.Clean(workspaceAbs) {
			return nil, validation("workspace_path", "workspace_path 与观察会话不一致")
		}
		var openCount int
		if err := s.DB().GetContext(ctx, &openCount, `SELECT COUNT(*) FROM observer_turns WHERE session_id = ? AND status = ?`, sessionID, observerStatusOpen); err != nil {
			return nil, err
		}
		if openCount > 0 {
			return nil, validation("session_id", "该观察会话仍有未结束的轮次")
		}
	}

	finalConversation := conversationID
	if !newSession {
		finalConversation = observerString(session.ConversationID)
		if finalConversation == "" {
			finalConversation = conversationID
		} else if conversationID != "" && finalConversation != conversationID {
			return nil, validation("conversation_id", "conversation_id 与观察会话不一致")
		}
	}
	var conversationArg any
	if finalConversation != "" {
		conversationArg = finalConversation
	}

	var maxIndex int
	if err := s.DB().GetContext(ctx, &maxIndex, `SELECT COALESCE(MAX(turn_index), 0) FROM observer_turns WHERE session_id = ?`, sessionID); err != nil {
		return nil, err
	}
	turnID := app.NewID("trn")
	beforeSnapshot, err := s.observerTakeSnapshot(sessionID, turnID, "before", workspaceAbs)
	if err != nil {
		return nil, err
	}
	now := app.Now()
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if newSession {
		if _, err := tx.ExecContext(ctx, `INSERT INTO observer_sessions
			(id, project_id, conversation_id, workspace_path, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			sessionID, projectID, conversationArg, workspaceAbs, now, now); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE observer_sessions SET conversation_id = ?, updated_at = ? WHERE id = ?`,
			conversationArg, now, sessionID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO observer_snapshots
		(id, session_id, turn_id, phase, manifest_path, file_count, total_bytes, created_at)
		VALUES (?, ?, ?, 'before', ?, ?, ?, ?)`,
		beforeSnapshot.ID, sessionID, turnID, beforeSnapshot.ManifestPath, beforeSnapshot.FileCount, beforeSnapshot.TotalBytes, now); err != nil {
		return nil, err
	}
	turnIndex := maxIndex + 1
	if _, err := tx.ExecContext(ctx, `INSERT INTO observer_turns
		(id, session_id, project_id, conversation_id, turn_index, user_message, status, before_snapshot_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		turnID, sessionID, projectID, conversationArg, turnIndex, in.UserMessage, observerStatusOpen, beforeSnapshot.ID, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &ObserverBeginResult{
		SessionID: sessionID, TurnID: turnID, TurnIndex: turnIndex,
		ConversationID: finalConversation, WorkspacePath: workspaceAbs,
		BeforeSnapshotID: beforeSnapshot.ID, FileCount: beforeSnapshot.FileCount, TotalBytes: beforeSnapshot.TotalBytes,
	}, nil
}

// ObserverRecordAction records a self-reported non-file operation (command,
// test, external API, git command or other) inside an open turn.
func (s *Service) ObserverRecordAction(ctx context.Context, in ObserverActionInput) (*ObserverAction, error) {
	projectID := strings.TrimSpace(in.ProjectID)
	if projectID == "" {
		return nil, validation("project_id", "project_id 不能为空")
	}
	if err := s.requireProjectRecord(ctx, projectID); err != nil {
		return nil, err
	}
	turnID := strings.TrimSpace(in.TurnID)
	if turnID == "" {
		return nil, validation("turn_id", "turn_id 不能为空")
	}
	turn, err := s.loadObserverTurn(ctx, turnID)
	if err != nil {
		if IsNotFound(err) {
			return nil, validation("turn_id", "观察轮次不存在")
		}
		return nil, err
	}
	if turn.ProjectID != projectID {
		return nil, validation("turn_id", "观察轮次不属于指定项目")
	}
	if turn.Status != observerStatusOpen {
		return nil, validation("turn_id", "观察轮次已结束，不能继续记录操作")
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if _, ok := observerActionKinds[kind]; !ok {
		return nil, validation("kind", "无效的操作类型")
	}
	summary := strings.TrimSpace(in.Summary)
	if summary == "" {
		return nil, validation("summary", "summary 不能为空")
	}
	metadata := in.Metadata.orEmpty()
	var metadataObject map[string]any
	if err := json.Unmarshal(metadata, &metadataObject); err != nil || metadataObject == nil {
		return nil, validation("metadata", "metadata 必须是 JSON 对象")
	}
	if len(metadata) == 0 {
		metadata = app.EmptyObject()
	}
	var seq int
	if err := s.DB().GetContext(ctx, &seq, `SELECT COALESCE(MAX(sequence), 0) + 1 FROM observer_actions WHERE turn_id = ?`, turnID); err != nil {
		return nil, err
	}
	now := app.Now()
	id := app.NewID("act")
	if _, err := s.DB().ExecContext(ctx, `INSERT INTO observer_actions
		(id, turn_id, kind, summary, target, command, detail, result, evidence, metadata, sequence, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, turnID, kind, summary, strings.TrimSpace(in.Target), strings.TrimSpace(in.Command),
		strings.TrimSpace(in.Detail), strings.TrimSpace(in.Result), strings.TrimSpace(in.Evidence),
		string(metadata), seq, now); err != nil {
		return nil, err
	}
	return &ObserverAction{
		ID: id, TurnID: turnID, Kind: kind, Summary: summary,
		Target: strings.TrimSpace(in.Target), Command: strings.TrimSpace(in.Command),
		Detail: strings.TrimSpace(in.Detail), Result: strings.TrimSpace(in.Result),
		Evidence: strings.TrimSpace(in.Evidence), Metadata: metadata, Sequence: seq, CreatedAt: now,
	}, nil
}

// ObserverFinishTurn takes the after snapshot, computes the file diff and
// stores the concise third-person observer record for one user turn.
func (s *Service) ObserverFinishTurn(ctx context.Context, in ObserverFinishInput) (*ObserverTurnRecord, error) {
	projectID := strings.TrimSpace(in.ProjectID)
	if projectID == "" {
		return nil, validation("project_id", "project_id 不能为空")
	}
	if err := s.requireProjectRecord(ctx, projectID); err != nil {
		return nil, err
	}
	turnID := strings.TrimSpace(in.TurnID)
	turn, err := s.loadObserverTurn(ctx, turnID)
	if err != nil {
		if IsNotFound(err) {
			return nil, validation("turn_id", "观察轮次不存在")
		}
		return nil, err
	}
	if turn.ProjectID != projectID {
		return nil, validation("turn_id", "观察轮次不属于指定项目")
	}
	if turn.Status != observerStatusOpen {
		return nil, validation("turn_id", "观察轮次已结束")
	}
	if strings.TrimSpace(in.AssistantAnswer) == "" {
		return nil, validation("assistant_answer", "assistant_answer 不能为空")
	}
	summary := strings.TrimSpace(in.Summary)
	if summary == "" {
		return nil, validation("summary", "summary 不能为空")
	}
	session, err := s.loadObserverSession(ctx, turn.SessionID)
	if err != nil {
		return nil, err
	}
	if turn.BeforeSnapshotID == nil || strings.TrimSpace(*turn.BeforeSnapshotID) == "" {
		return nil, validation("turn_id", "观察轮次缺少开始快照")
	}
	beforeSnapshot, err := s.loadObserverSnapshot(ctx, *turn.BeforeSnapshotID)
	if err != nil {
		return nil, err
	}
	beforeManifest, err := s.observerLoadManifest(beforeSnapshot.ManifestPath)
	if err != nil {
		return nil, err
	}
	afterSnapshot, err := s.observerTakeSnapshot(turn.SessionID, turn.ID, "after", session.WorkspacePath)
	if err != nil {
		return nil, err
	}
	changes, err := s.observerApplyTextDiffs(turn.SessionID, turn.ID, beforeManifest, &afterSnapshot.Manifest)
	if err != nil {
		return nil, err
	}
	changesJSON, err := json.Marshal(changes)
	if err != nil {
		return nil, err
	}
	now := app.Now()
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO observer_snapshots
		(id, session_id, turn_id, phase, manifest_path, file_count, total_bytes, created_at)
		VALUES (?, ?, ?, 'after', ?, ?, ?, ?)`,
		afterSnapshot.ID, turn.SessionID, turn.ID, afterSnapshot.ManifestPath, afterSnapshot.FileCount, afterSnapshot.TotalBytes, now); err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE observer_turns SET assistant_answer = ?, summary = ?,
		verification = ?, limitations = ?, status = ?, after_snapshot_id = ?, changes_json = ?, finished_at = ?
		WHERE id = ? AND status = ?`,
		in.AssistantAnswer, summary, strings.TrimSpace(in.Verification), strings.TrimSpace(in.Limitations),
		observerStatusFinished, afterSnapshot.ID, string(changesJSON), now, turn.ID, observerStatusOpen)
	if err != nil {
		return nil, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, validation("turn_id", "观察轮次已结束")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE observer_sessions SET updated_at = ? WHERE id = ?`, now, turn.SessionID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	turn.AssistantAnswer = in.AssistantAnswer
	turn.Summary = summary
	turn.Verification = strings.TrimSpace(in.Verification)
	turn.Limitations = strings.TrimSpace(in.Limitations)
	turn.Status = observerStatusFinished
	turn.AfterSnapshotID = &afterSnapshot.ID
	turn.ChangesJSON = string(changesJSON)
	turn.FinishedAt = &now
	return s.observerTurnRecord(ctx, turn)
}

// ObserverListTurns returns finished/open turn records scoped to a project.
func (s *Service) ObserverListTurns(ctx context.Context, in ObserverListInput) ([]ObserverTurnRecord, error) {
	projectID := strings.TrimSpace(in.ProjectID)
	if projectID == "" {
		return nil, validation("project_id", "project_id 不能为空")
	}
	if err := s.requireProjectRecord(ctx, projectID); err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if sessionID := strings.TrimSpace(in.SessionID); sessionID != "" {
		session, err := s.loadObserverSession(ctx, sessionID)
		if err != nil {
			return nil, validation("session_id", "观察会话不存在")
		}
		if session.ProjectID != projectID {
			return nil, validation("session_id", "观察会话不属于指定项目")
		}
	}
	query := `SELECT * FROM observer_turns WHERE project_id = ?`
	args := []any{projectID}
	if sessionID := strings.TrimSpace(in.SessionID); sessionID != "" {
		query += ` AND session_id = ?`
		args = append(args, sessionID)
	}
	if conversationID := strings.TrimSpace(in.ConversationID); conversationID != "" {
		query += ` AND conversation_id = ?`
		args = append(args, conversationID)
	}
	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows := []observerTurnRow{}
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	records := make([]ObserverTurnRecord, 0, len(rows))
	for i := range rows {
		record, err := s.observerTurnRecord(ctx, &rows[i])
		if err != nil {
			return nil, err
		}
		records = append(records, *record)
	}
	return records, nil
}
