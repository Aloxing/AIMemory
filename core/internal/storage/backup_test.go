package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestValidateBackupFile(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	path := store.DBPath
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := ValidateBackupFile(path); err != nil {
		t.Fatalf("valid AIMemory backup rejected: %v", err)
	}

	otherPath := filepath.Join(dir, "other.db")
	other, err := sql.Open("sqlite", otherPath)
	if err != nil {
		t.Fatalf("open unrelated sqlite: %v", err)
	}
	if _, err := other.Exec(`CREATE TABLE unrelated (id INTEGER)`); err != nil {
		t.Fatalf("create unrelated table: %v", err)
	}
	_ = other.Close()
	if err := ValidateBackupFile(otherPath); err == nil {
		t.Fatalf("unrelated SQLite database was accepted as an AIMemory backup")
	}
}
