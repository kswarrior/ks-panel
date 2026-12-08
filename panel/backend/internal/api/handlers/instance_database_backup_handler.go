// Package handlers: instance_database_backup_handler.go owns engine-specific
// logical backups for panel-provisioned allocations.
//
// Backups shell out to the engine's official client (mysqldump/mariadb-dump or
// pg_dump/pg_restore) because a logical dump cannot be produced safely from
// SQL alone. Passwords travel through the child process environment, never the
// command line. When the client binaries are absent or the engine has no
// practical dump path, the API returns an explicit unsupported error instead
// of a fake success. MongoDB and Redis are documented as unsupported for
// panel-managed backups.

package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/example/kspanel/internal/config"
	"github.com/example/kspanel/internal/dbprov"
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

const maxDatabaseBackupBytes int64 = 512 << 20
const databaseBackupTimeout = 30 * time.Minute

var dbBackupJobs = struct {
	sync.Mutex
	m map[int64]context.CancelFunc
}{m: map[int64]context.CancelFunc{}}

var dbBackupSem = make(chan struct{}, 3)

func backupStoreDir(databaseID int64) string {
	return filepath.Join(config.DataDir(), "databases", "backups", strconv.FormatInt(databaseID, 10))
}

func registerDBJob(id int64, cancel context.CancelFunc) {
	dbBackupJobs.Lock()
	dbBackupJobs.m[id] = cancel
	dbBackupJobs.Unlock()
}

func unregisterDBJob(id int64) {
	dbBackupJobs.Lock()
	delete(dbBackupJobs.m, id)
	dbBackupJobs.Unlock()
}

func cancelDBJob(id int64) bool {
	dbBackupJobs.Lock()
	cancel, ok := dbBackupJobs.m[id]
	dbBackupJobs.Unlock()
	if ok {
		cancel()
	}
	return ok
}

func randomSuffix() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}

// loadBackupContext resolves the managed allocation plus engine adapter and
// verifies the caller may manage backups. It returns the access flags too.
func loadBackupContext(w http.ResponseWriter, r *http.Request) (*databaseOperand, *repository.InstanceDatabaseBackupRepository, func(), bool) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return nil, nil, nil, false
	}
	if !access.allowsAny(InstPermDatabaseBackup, InstPermDatabaseUpdate) {
		con.Close()
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return nil, nil, nil, false
	}
	dbID, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		con.Close()
		return nil, nil, nil, false
	}
	op, err := loadDatabaseOperand(con, inst.ID, dbID)
	if err != nil {
		con.Close()
		writeOperandError(w, err)
		return nil, nil, nil, false
	}
	if !op.alloc.Managed || op.prov == nil {
		con.Close()
		writeJSONStatus(w, http.StatusConflict, map[string]any{
			"error": "backups are only available for panel-provisioned databases",
		})
		return nil, nil, nil, false
	}
	r = r.WithContext(context.WithValue(r.Context(), backupInstanceKey{}, inst.ID))
	_ = r
	closeFn := func() { con.Close() }
	return op, repository.NewInstanceDatabaseBackupRepository(con), closeFn, true
}

type backupInstanceKey struct{}

func backupDatabaseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "backup_id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid backup id"})
		return 0, false
	}
	return id, true
}

// ListInstanceDatabaseBackupsHandler serves GET
// /api/instances/{id}/databases/{db_id}/backups.
func ListInstanceDatabaseBackupsHandler(w http.ResponseWriter, r *http.Request) {
	op, repo, closeFn, ok := loadBackupContext(w, r)
	if !ok {
		return
	}
	defer closeFn()
	rows, err := repo.List(op.alloc.ID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load backups"})
		return
	}
	_, runErr := exec.LookPath("mysqldump")
	_, runErr2 := exec.LookPath("pg_dump")
	writeJSON(w, map[string]any{
		"backups":          rows,
		"backup_supported": dbprov.BackupSupported(op.alloc.Engine),
		"tools_available":  runErr == nil || runErr2 == nil,
	})
}

// CreateInstanceDatabaseBackupHandler serves POST
// /api/instances/{id}/databases/{db_id}/backups.
func CreateInstanceDatabaseBackupHandler(w http.ResponseWriter, r *http.Request) {
	op, repo, closeFn, ok := loadBackupContext(w, r)
	if !ok {
		return
	}
	instanceID, _ := UserIDFromContext(r)
	_ = instanceID
	defer closeFn()
	if op.prov.State != repository.DBStateActive {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "database is not active; finish provisioning first"})
		return
	}
	tool, err := dbprov.DumpCommand(op.alloc.Engine, op.hostConnection(), op.resource(""))
	if err != nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	bin, err := findTool(tool.Candidates)
	if err != nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]any{
			"error": fmt.Sprintf("backup client not installed on the panel host: %v", err),
		})
		return
	}
	running, err := repo.CountRunning(op.alloc.ID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to check running backups"})
		return
	}
	if running >= 2 {
		writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{"error": "two backups are already running for this database"})
		return
	}
	select {
	case dbBackupSem <- struct{}{}:
	default:
		writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{"error": "backup capacity is busy; try again shortly"})
		return
	}
	row, err := repo.Create(op.alloc.ID, op.alloc.Engine, int64(0))
	if err != nil {
		<-dbBackupSem
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to create backup record"})
		return
	}
	auditInst(r, op.alloc.InstanceID, "databases.backup_start", fmt.Sprintf("started backup #%d for database %q", row.ID, op.alloc.Name))
	go runDatabaseBackup(row.ID, op.alloc.ID, op.alloc.Engine, bin, tool, op.hostConnection(), op.resource(""))
	writeJSONStatus(w, http.StatusAccepted, map[string]any{"backup": row})
}

func findTool(candidates []string) (string, error) {
	var lastErr error = errors.New("no candidate binaries configured")
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		} else {
			lastErr = err
		}
	}
	return "", lastErr
}

func runDatabaseBackup(backupID, databaseID int64, engineName, bin string, tool dbprov.ToolCommand, host dbprov.Host, res dbprov.Resource) {
	_ = engineName
	_ = host
	_ = res
	defer func() { <-dbBackupSem }()
	ctx, cancel := context.WithTimeout(context.Background(), databaseBackupTimeout)
	defer cancel()
	registerDBJob(backupID, cancel)
	defer unregisterDBJob(backupID)

	con, err := repository.OpenDB()
	if err != nil {
		return
	}
	repo := repository.NewInstanceDatabaseBackupRepository(con)
	defer con.Close()
	if err := repo.MarkStatus(backupID, repository.DBBackupRunning, "", 0, ""); err != nil {
		return
	}

	dir := backupStoreDir(databaseID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		_ = repo.MarkStatus(backupID, repository.DBBackupFailed, "", 0, "failed to create backup directory")
		return
	}
	filename := fmt.Sprintf("backup_%d_%s%s", time.Now().UnixNano(), randomSuffix(), tool.Extension)
	partPath := filepath.Join(dir, filename+".part")
	finalPath := filepath.Join(dir, filename)
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = repo.MarkStatus(backupID, repository.DBBackupFailed, "", 0, "failed to open backup file")
		return
	}

	cmd := exec.CommandContext(ctx, bin, tool.Args...)
	cmd.Env = append(os.Environ(), tool.Env...)
	limited := &limitedWriter{w: f, remaining: maxDatabaseBackupBytes}
	cmd.Stdout = limited
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	closeErr := f.Close()

	if runErr != nil || closeErr != nil || limited.exceeded {
		_ = os.Remove(partPath)
		msg := stringsTrim(stderr.String())
		switch {
		case limited.exceeded:
			msg = fmt.Sprintf("backup exceeded the %d MB limit", maxDatabaseBackupBytes>>20)
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			msg = "backup timed out"
		case errors.Is(ctx.Err(), context.Canceled):
			_ = repo.MarkStatus(backupID, repository.DBBackupCancelled, "", 0, "cancelled")
			auditBackupSystem(databaseID, backupID, "databases.backup_cancelled", "backup cancelled")
			return
		case msg == "":
			msg = "backup command failed"
		}
		_ = repo.MarkStatus(backupID, repository.DBBackupFailed, "", 0, msg)
		auditBackupSystem(databaseID, backupID, "databases.backup_failed", msg)
		return
	}
	info, err := os.Stat(partPath)
	if err != nil {
		_ = os.Remove(partPath)
		_ = repo.MarkStatus(backupID, repository.DBBackupFailed, "", 0, "backup file missing after dump")
		return
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		_ = repo.MarkStatus(backupID, repository.DBBackupFailed, "", 0, "failed to finalize backup file")
		return
	}
	_ = os.Chmod(finalPath, 0o600)
	if err := repo.MarkStatus(backupID, repository.DBBackupCompleted, filename, info.Size(), ""); err != nil {
		_ = os.Remove(finalPath)
		return
	}
	auditBackupSystem(databaseID, backupID, "databases.backup",
		fmt.Sprintf("backup #%d completed (%d bytes)", backupID, info.Size()))
}

// DownloadInstanceDatabaseBackupHandler serves GET
// /api/instances/{id}/databases/{db_id}/backups/{backup_id}/download.
func DownloadInstanceDatabaseBackupHandler(w http.ResponseWriter, r *http.Request) {
	op, repo, closeFn, ok := loadBackupContext(w, r)
	if !ok {
		return
	}
	defer closeFn()
	backupID, ok := backupDatabaseID(w, r)
	if !ok {
		return
	}
	row, err := repo.Get(op.alloc.ID, backupID)
	if err != nil || row.Status != repository.DBBackupCompleted || row.Filename == "" {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "completed backup not found"})
		return
	}
	path, err := safeBackupPath(op.alloc.ID, row.Filename)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "invalid backup path"})
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "backup file not found"})
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to stat backup file"})
		return
	}
	auditInst(r, op.alloc.InstanceID, "databases.backup_download", fmt.Sprintf("downloaded backup #%d", backupID))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(row.Filename)))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(row.Filename), info.ModTime(), f)
}

func safeBackupPath(databaseID int64, filename string) (string, error) {
	base := filepath.Base(filename)
	if base == "." || base == string(filepath.Separator) || stringsTrim(base) == "" || base != filename {
		return "", errors.New("invalid filename")
	}
	dir := backupStoreDir(databaseID)
	path := filepath.Join(dir, base)
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || filepath.IsAbs(rel) {
		return "", errors.New("path escapes backup directory")
	}
	return path, nil
}

// RestoreInstanceDatabaseBackupHandler serves POST
// /api/instances/{id}/databases/{db_id}/backups/{backup_id}/restore.
func RestoreInstanceDatabaseBackupHandler(w http.ResponseWriter, r *http.Request) {
	op, repo, closeFn, ok := loadBackupContext(w, r)
	if !ok {
		return
	}
	defer closeFn()
	backupID, ok := backupDatabaseID(w, r)
	if !ok {
		return
	}
	row, err := repo.Get(op.alloc.ID, backupID)
	if err != nil || row.Status != repository.DBBackupCompleted || row.Filename == "" {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "completed backup not found"})
		return
	}
	if row.RestoreStatus == "RUNNING" {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "a restore is already running for this backup"})
		return
	}
	if running, _ := repo.CountRunning(op.alloc.ID); running > 0 {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "wait for the running backup to finish before restoring"})
		return
	}
	tool, err := dbprov.RestoreCommand(op.alloc.Engine, op.hostConnection(), op.resource(""))
	if err != nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	bin, err := findTool(tool.Candidates)
	if err != nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]any{
			"error": fmt.Sprintf("restore client not installed on the panel host: %v", err),
		})
		return
	}
	path, err := safeBackupPath(op.alloc.ID, row.Filename)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "invalid backup path"})
		return
	}
	if _, err := os.Stat(path); err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "backup file not found"})
		return
	}
	select {
	case dbBackupSem <- struct{}{}:
	default:
		writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{"error": "backup capacity is busy; try again shortly"})
		return
	}
	if err := repo.MarkRestore(backupID, "RUNNING", ""); err != nil {
		<-dbBackupSem
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to start restore"})
		return
	}
	auditInst(r, op.alloc.InstanceID, "databases.restore_start", fmt.Sprintf("started restore of backup #%d", backupID))
	go runDatabaseRestore(backupID, op.alloc.ID, bin, tool, path)
	writeJSONStatus(w, http.StatusAccepted, map[string]any{"ok": true, "restore_status": "RUNNING"})
}

func runDatabaseRestore(backupID, databaseID int64, bin string, tool dbprov.ToolCommand, path string) {
	defer func() { <-dbBackupSem }()
	ctx, cancel := context.WithTimeout(context.Background(), databaseBackupTimeout)
	defer cancel()
	registerDBJob(backupID, cancel)
	defer unregisterDBJob(backupID)

	con, err := repository.OpenDB()
	if err != nil {
		return
	}
	repo := repository.NewInstanceDatabaseBackupRepository(con)
	defer con.Close()
	src, err := os.Open(path)
	if err != nil {
		_ = repo.MarkRestore(backupID, "FAILED", "backup file not found")
		return
	}
	defer src.Close()
	cmd := exec.CommandContext(ctx, bin, tool.Args...)
	cmd.Env = append(os.Environ(), tool.Env...)
	cmd.Stdin = src
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := stringsTrim(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			msg = "restore timed out"
		}
		_ = repo.MarkRestore(backupID, "FAILED", msg)
		auditBackupSystem(databaseID, backupID, "databases.restore_failed", msg)
		return
	}
	_ = repo.MarkRestore(backupID, "COMPLETED", "")
	auditBackupSystem(databaseID, backupID, "databases.restore", "restore completed")
}

// CancelInstanceDatabaseBackupHandler serves POST
// /api/instances/{id}/databases/{db_id}/backups/{backup_id}/cancel.
func CancelInstanceDatabaseBackupHandler(w http.ResponseWriter, r *http.Request) {
	op, repo, closeFn, ok := loadBackupContext(w, r)
	if !ok {
		return
	}
	defer closeFn()
	backupID, ok := backupDatabaseID(w, r)
	if !ok {
		return
	}
	row, err := repo.Get(op.alloc.ID, backupID)
	if err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "backup not found"})
		return
	}
	if row.Status != repository.DBBackupRunning && row.Status != repository.DBBackupPending {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "backup is not running"})
		return
	}
	if !cancelDBJob(backupID) {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "backup is no longer running"})
		return
	}
	auditInst(r, op.alloc.InstanceID, "databases.backup_cancel", fmt.Sprintf("requested cancellation of backup #%d", backupID))
	writeJSON(w, map[string]any{"ok": true})
}

// DeleteInstanceDatabaseBackupHandler serves DELETE
// /api/instances/{id}/databases/{db_id}/backups/{backup_id}.
func DeleteInstanceDatabaseBackupHandler(w http.ResponseWriter, r *http.Request) {
	op, repo, closeFn, ok := loadBackupContext(w, r)
	if !ok {
		return
	}
	defer closeFn()
	backupID, ok := backupDatabaseID(w, r)
	if !ok {
		return
	}
	row, err := repo.Get(op.alloc.ID, backupID)
	if err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "backup not found"})
		return
	}
	if row.Status == repository.DBBackupRunning || row.RestoreStatus == "RUNNING" {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "backup is busy"})
		return
	}
	filename, err := repo.Delete(op.alloc.ID, backupID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to delete backup record"})
		return
	}
	if filename != "" {
		if path, perr := safeBackupPath(op.alloc.ID, filename); perr == nil {
			_ = os.Remove(path)
		}
	}
	auditInst(r, op.alloc.InstanceID, "databases.backup_delete", fmt.Sprintf("deleted backup #%d", backupID))
	writeJSON(w, map[string]any{"ok": true})
}

// auditBackupSystem records background job outcomes against the database's
// instance so they appear in the instance Activity feed.
func auditBackupSystem(databaseID, backupID int64, action, detail string) {
	con, err := repository.OpenDB()
	if err != nil {
		return
	}
	defer con.Close()
	var instanceID int64
	if err := con.QueryRow(rebindSQL(con, `SELECT instance_id FROM instance_databases WHERE id = ?`), databaseID).Scan(&instanceID); err != nil {
		return
	}
	RecordActivity(nil, repository.ActivityInput{
		Category: "instance", Action: action, TargetID: &instanceID,
		Message: fmt.Sprintf("%s (backup #%d)", detail, backupID),
	})
}

type limitedWriter struct {
	w         io.Writer
	remaining int64
	exceeded  bool
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.exceeded {
		return 0, errors.New("size limit exceeded")
	}
	if int64(len(p)) > l.remaining {
		l.exceeded = true
		return 0, errors.New("size limit exceeded")
	}
	n, err := l.w.Write(p)
	l.remaining -= int64(n)
	return n, err
}

func stringsTrim(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 4000 {
		s = s[:4000]
	}
	return s
}
