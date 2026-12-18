-- Per-turn observer records. File snapshots are stored under the AIMemory data
-- directory. These tables store the session/turn/action metadata and the
-- structured result of the snapshot comparison.

CREATE TABLE IF NOT EXISTS observer_sessions (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  conversation_id TEXT,
  workspace_path TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_observer_sessions_project ON observer_sessions(project_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_observer_sessions_conversation ON observer_sessions(conversation_id);

CREATE TABLE IF NOT EXISTS observer_turns (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL,
  project_id TEXT NOT NULL,
  conversation_id TEXT,
  turn_index INTEGER NOT NULL,
  user_message TEXT NOT NULL DEFAULT '',
  assistant_answer TEXT NOT NULL DEFAULT '',
  summary TEXT NOT NULL DEFAULT '',
  verification TEXT NOT NULL DEFAULT '',
  limitations TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'open',
  before_snapshot_id TEXT,
  after_snapshot_id TEXT,
  changes_json TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL,
  finished_at TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_observer_turns_session_index ON observer_turns(session_id, turn_index);
CREATE UNIQUE INDEX IF NOT EXISTS idx_observer_turns_one_open ON observer_turns(session_id) WHERE status = 'open';
CREATE INDEX IF NOT EXISTS idx_observer_turns_project ON observer_turns(project_id, created_at);
CREATE INDEX IF NOT EXISTS idx_observer_turns_conversation ON observer_turns(conversation_id, created_at);

CREATE TABLE IF NOT EXISTS observer_actions (
  id TEXT PRIMARY KEY,
  turn_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  summary TEXT NOT NULL DEFAULT '',
  target TEXT NOT NULL DEFAULT '',
  command TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT '',
  result TEXT NOT NULL DEFAULT '',
  evidence TEXT NOT NULL DEFAULT '',
  metadata TEXT NOT NULL DEFAULT '{}',
  sequence INTEGER NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_observer_actions_turn ON observer_actions(turn_id, sequence);
CREATE UNIQUE INDEX IF NOT EXISTS idx_observer_actions_turn_sequence ON observer_actions(turn_id, sequence);

CREATE TABLE IF NOT EXISTS observer_snapshots (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL,
  turn_id TEXT NOT NULL,
  phase TEXT NOT NULL,
  manifest_path TEXT NOT NULL,
  file_count INTEGER NOT NULL DEFAULT 0,
  total_bytes INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_observer_snapshots_turn ON observer_snapshots(turn_id, phase);
CREATE UNIQUE INDEX IF NOT EXISTS idx_observer_snapshots_turn_phase ON observer_snapshots(turn_id, phase);
