package storage

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

var requiredBackupTables = []string{
	"schema_migrations", "app_settings", "projects", "conversations", "messages",
	"message_parts", "model_runs", "model_providers", "model_catalog", "api_keys",
}

// ValidateBackupFile checks that path is a readable SQLite database created by
// AIMemory. It is used by the desktop restore flow before any live database is
// replaced, so an unrelated SQLite file cannot silently wipe user data.
func ValidateBackupFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("无法读取备份文件: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() < 100 {
		return fmt.Errorf("备份文件无效或过小")
	}
	uriPath := filepath.ToSlash(abs)
	if runtime.GOOS == "windows" && !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	dsn := (&url.URL{Scheme: "file", Path: uriPath}).String() + "?mode=ro&immutable=1"
	db, err := sqlx.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("打开备份数据库失败: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	var integrity string
	if err := db.Get(&integrity, `PRAGMA integrity_check`); err != nil {
		return fmt.Errorf("备份完整性检查失败: %w", err)
	}
	if integrity != "ok" {
		return fmt.Errorf("备份完整性检查未通过: %s", integrity)
	}
	names := []string{}
	if err := db.Select(&names, `SELECT name FROM sqlite_master WHERE type = 'table'`); err != nil {
		return fmt.Errorf("读取备份表结构失败: %w", err)
	}
	found := make(map[string]bool, len(names))
	for _, name := range names {
		found[name] = true
	}
	for _, required := range requiredBackupTables {
		if !found[required] {
			return fmt.Errorf("所选文件不是 AIMemory 数据库备份（缺少表 %s）", required)
		}
	}
	return nil
}
