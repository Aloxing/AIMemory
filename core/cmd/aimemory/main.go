package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"aimemory/internal/api"
	"aimemory/internal/security"
	"aimemory/internal/service"
	"aimemory/internal/storage"
)

const version = "1.1.0"

type readyInfo struct {
	Port    int    `json:"port"`
	Host    string `json:"host"`
	Token   string `json:"token"`
	Version string `json:"version"`
	DataDir string `json:"data_dir"`
	PID     int    `json:"pid"`
}

func main() {
	var (
		dataDir        = flag.String("data-dir", "", "data directory (defaults to %LOCALAPPDATA%\\AIMemoryData on Windows or ~/.local/share/AIMemoryData)")
		host           = flag.String("host", "", "listen host; empty uses app_settings security.bind_loopback_only (default loopback)")
		port           = flag.Int("port", 0, "listen port; 0 picks a random available local port")
		token          = flag.String("token", "", "local service token (defaults to a persisted random token)")
		watchStdin     = flag.Bool("watch-stdin", false, "shut down when stdin closes (used by the Tauri desktop shell)")
		openBrowser    = flag.Bool("open-browser", false, "reserved; no browser is launched by the core service")
		validateBackup = flag.String("validate-backup", "", "validate an AIMemory SQLite backup file and exit")
	)
	flag.Parse()
	_ = openBrowser

	if *validateBackup != "" {
		if err := storage.ValidateBackupFile(*validateBackup); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("AIMEMORY_BACKUP_VALID")
		return
	}

	dir := *dataDir
	if rolesEnv := strings.TrimSpace(os.Getenv("AIMEMORY_DATA_DIR")); dir == "" && rolesEnv != "" {
		dir = rolesEnv
	}
	if dir == "" {
		dir = defaultDataDir()
	}
	store, err := storage.Open(dir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer store.Close()

	listenHost := resolveListenHost(store, *host)
	tokenValue := strings.TrimSpace(*token)
	if tokenValue == "" {
		tokenValue = strings.TrimSpace(os.Getenv("AIMEMORY_TOKEN"))
	}
	if tokenValue == "" {
		tokenValue, err = loadOrCreateServiceToken(store.DataDir)
		if err != nil {
			log.Fatalf("service token: %v", err)
		}
	}
	if len(tokenValue) < 16 {
		log.Fatalf("service token is too short")
	}

	logFile, err := os.OpenFile(filepath.Join(store.DataDir, "logs", "core.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		defer logFile.Close()
		log.SetOutput(io.MultiWriter(os.Stderr, logFile))
	}

	addr := net.JoinHostPort(listenHost, fmt.Sprintf("%d", *port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen on %s: %v", addr, err)
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port

	svc := service.New(store)
	svc.Version = version
	svc.Host = listenHost
	svc.Port = actualPort

	apiServer := api.New(svc, tokenValue)
	httpServer := &http.Server{
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	ready := readyInfo{Port: actualPort, Host: listenHost, Token: tokenValue, Version: version, DataDir: store.DataDir, PID: os.Getpid()}
	readyBytes, _ := json.Marshal(ready)
	fmt.Println("AIMEMORY_READY " + string(readyBytes))
	log.Printf("AIMemory Core %s ready on http://%s:%d (data: %s)", version, listenHost, actualPort, store.DataDir)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if attachments, err := svc.PurgeModelProxyAttachments(ctx); err != nil {
			log.Printf("model proxy attachment cleanup: %v", err)
		} else if attachments.AttachmentsRemoved > 0 || attachments.FilesRemoved > 0 {
			log.Printf("model proxy attachment cleanup: removed %d attachments (%d files, %d bytes)",
				attachments.AttachmentsRemoved, attachments.FilesRemoved, attachments.FileBytesFreed)
			apiServer.NotifyDataChanged()
		}
		result, err := svc.EnforceModelProxyRetention(ctx)
		if err != nil {
			log.Printf("model proxy retention: %v", err)
			return
		}
		if result.ConversationsCompacted > 0 {
			log.Printf("model proxy retention: compacted %d conversations (%d recorded bytes), usage stats kept",
				result.ConversationsCompacted, result.BytesFreed)
			apiServer.NotifyDataChanged()
			// Reclaim space once after deleting a meaningful amount of legacy
			// proxy data. Routine per-request pruning reuses free pages.
			if result.BytesFreed >= 32*1024*1024 {
				compacted := svc.CompactDatabase(ctx)
				log.Printf("model proxy retention: database compacted, %d -> %d bytes",
					compacted.DatabaseBytesBefore, compacted.DatabaseBytesAfter)
				apiServer.NotifyDataChanged()
			}
		}
	}()

	shutdown := make(chan string, 2)
	if *watchStdin {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			shutdown <- "stdin closed"
		}()
	}
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		shutdown <- "signal " + sig.String()
	}()

	select {
	case reason := <-shutdown:
		log.Printf("shutting down: %s", reason)
	case err := <-serverErr:
		if err != nil {
			log.Printf("server error: %v", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

func defaultDataDir() string {
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "AIMemoryData")
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "share", "AIMemoryData")
	}
	return filepath.Join(".", "AIMemoryData")
}

func resolveListenHost(store *storage.Store, explicit string) string {
	if host := strings.TrimSpace(explicit); host != "" {
		return host
	}
	var raw string
	if err := store.DB.Get(&raw, `SELECT value FROM app_settings WHERE key = 'security'`); err == nil {
		var settings struct {
			BindLoopbackOnly *bool `json:"bind_loopback_only"`
		}
		if json.Unmarshal([]byte(raw), &settings) == nil && settings.BindLoopbackOnly != nil && !*settings.BindLoopbackOnly {
			return "0.0.0.0"
		}
	}
	return "127.0.0.1"
}

func loadOrCreateServiceToken(dataDir string) (string, error) {
	path := filepath.Join(dataDir, "service-token")
	if data, err := os.ReadFile(path); err == nil {
		if tok := strings.TrimSpace(string(data)); len(tok) >= 16 {
			return tok, nil
		}
	}
	tok, err := security.GenerateToken()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(tok+"\n"), 0o600); err != nil {
		return "", err
	}
	return tok, nil
}
