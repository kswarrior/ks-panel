// Package appsvc runs persistent application installations on an edge node.
//
// Unlike the one-shot exec-rpc/host-exec RPCs, an installation survives the
// request that started it: the supervisor owns the child process, persists
// its desired/actual state to disk, captures bounded stdout/stderr logs and
// adopts or restarts the process after an edge restart. The panel keeps the
// durable installation row/revision; this package is the workload supervisor
// on the node (no HTTP request is held open).
package appsvc

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/example/ksedge/internal/execstage"
)

// Wire limits (mirror the panel's appspec constants; the edge re-enforces).
const (
	maxCommandBytes = 64 << 10
	maxEnvKeys      = 64
	maxEnvValueSize = 32 << 10
	maxLogTail      = 256 << 10
	maxMemoryMB     = 1 << 20
	maxPIDs         = 1 << 16
	defaultGraceSec = 10
	maxGraceSec     = 120
)

// Service lifecycle states (wire-compatible with the panel).
const (
	StatusStarting = "starting"
	StatusRunning  = "running"
	StatusStopping = "stopping"
	StatusStopped  = "stopped"
	StatusFailed   = "failed"
	StatusError    = "error"
)

// Limits are the optional host-process bounds.
type Limits struct {
	MemoryMB int64 `json:"memory_mb,omitempty"`
	PIDs     int64 `json:"pids,omitempty"`
}

// StartRequest creates/replaces the supervised process for an installation.
type StartRequest struct {
	Token          string            `json:"token"`
	InstallationID int64             `json:"installation_id"`
	Revision       int64             `json:"revision"`
	Name           string            `json:"name"`
	Command        string            `json:"command"`
	Env            map[string]string `json:"env,omitempty"`
	Files          []execstage.File  `json:"files,omitempty"`
	AutoRestart    bool              `json:"auto_restart"`
	Limits         Limits            `json:"limits,omitempty"`
}

// StopRequest stops the supervised process for an installation.
type StopRequest struct {
	Token          string `json:"token"`
	InstallationID int64  `json:"installation_id"`
	GraceSec       int    `json:"grace_sec,omitempty"`
}

// StatusRequest asks the edge for the real process state.
type StatusRequest struct {
	Token          string `json:"token"`
	InstallationID int64  `json:"installation_id"`
}

// LogsRequest reads a bounded tail of one log stream.
type LogsRequest struct {
	Token          string `json:"token"`
	InstallationID int64  `json:"installation_id"`
	Stream         string `json:"stream,omitempty"` // stdout|stderr (default stdout)
	TailBytes      int    `json:"tail_bytes,omitempty"`
}

// DeleteRequest permanently removes the installation's edge work/log state.
type DeleteRequest struct {
	Token          string `json:"token"`
	InstallationID int64  `json:"installation_id"`
}

// ServiceStatus is the wire status envelope.
type ServiceStatus struct {
	OK             bool   `json:"ok"`
	ID             int64  `json:"installation_id"`
	Status         string `json:"status"`
	PID            int    `json:"pid"`
	Revision       int64  `json:"revision"`
	StartedAt      string `json:"started_at,omitempty"`
	StoppedAt      string `json:"stopped_at,omitempty"`
	UptimeSec      int64  `json:"uptime_sec"`
	LastExitCode   int    `json:"last_exit_code"`
	LastError      string `json:"last_error,omitempty"`
	AutoRestart    bool   `json:"auto_restart"`
	RestartCount   int    `json:"restart_count"`
	LogBytesStdout int64  `json:"log_bytes_stdout"`
	LogBytesStderr int64  `json:"log_bytes_stderr"`
	Error          string `json:"error,omitempty"`
}

// StartResponse adds the idempotency signal.
type StartResponse struct {
	ServiceStatus
	AlreadyRunning bool `json:"already_running"`
}

// LogsResponse carries one tail chunk plus the full current file size.
type LogsResponse struct {
	OK        bool   `json:"ok"`
	Stream    string `json:"stream"`
	Data      string `json:"data"`
	Size      int64  `json:"size"`
	Truncated bool   `json:"truncated"`
	Error     string `json:"error,omitempty"`
}

type persisted struct {
	ID           int64             `json:"id"`
	Revision     int64             `json:"revision"`
	Name         string            `json:"name"`
	Command      string            `json:"command"`
	Env          map[string]string `json:"env"`
	AutoRestart  bool              `json:"auto_restart"`
	Limits       Limits            `json:"limits"`
	Desired      string            `json:"desired"`
	Status       string            `json:"status"`
	PID          int               `json:"pid"`
	StartTicks   uint64            `json:"start_ticks"`
	StartedAt    string            `json:"started_at"`
	StoppedAt    string            `json:"stopped_at"`
	LastExitCode int               `json:"last_exit_code"`
	LastError    string            `json:"last_error"`
	RestartCount int               `json:"restart_count"`
	UpdatedAt    string            `json:"updated_at"`
}

type service struct {
	mu       sync.Mutex
	st       persisted
	dir      string
	cmd      *exec.Cmd
	stopping bool
	// generation increments on every start/stop so stale monitor goroutines
	// cannot overwrite a newer lifecycle decision.
	generation uint64
}

// Supervisor owns every installation process on this edge.
type Supervisor struct {
	root     string
	mu       sync.Mutex
	services map[int64]*service
}

// NewSupervisor creates (and loads persisted state for) the supervisor.
// root should be an absolute private directory; it is created 0700.
func NewSupervisor(root string) (*Supervisor, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("appsvc: state root is required")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("appsvc: create state dir: %w", err)
	}
	s := &Supervisor{root: filepath.Clean(root), services: make(map[int64]*service)}
	s.load()
	return s, nil
}

// Root returns the absolute state root (diagnostics).
func (s *Supervisor) Root() string { return s.root }

func (s *Supervisor) dirFor(id int64) string { return filepath.Join(s.root, fmt.Sprintf("app_%d", id)) }

// load reads persisted state and adopts still-running processes.
func (s *Supervisor) load() {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(s.root, e.Name())
		raw, rerr := os.ReadFile(filepath.Join(dir, "state.json"))
		if rerr != nil {
			continue
		}
		var st persisted
		if json.Unmarshal(raw, &st) != nil || st.ID <= 0 {
			continue
		}
		svc := &service{st: st, dir: dir}
		if st.PID > 0 && processMatches(st.PID, st.StartTicks) {
			svc.st.Status = StatusRunning
			s.mu.Lock()
			s.services[st.ID] = svc
			s.mu.Unlock()
			go s.adopt(svc)
			continue
		}
		// Process died while the edge was restarting.
		svc.st.Status = StatusStopped
		svc.st.PID = 0
		svc.st.StartTicks = 0
		if st.Desired == "running" && st.AutoRestart {
			s.mu.Lock()
			s.services[st.ID] = svc
			s.mu.Unlock()
			go s.restartAfterExit(svc, svc.generation)
			continue
		}
		s.mu.Lock()
		s.services[st.ID] = svc
		s.mu.Unlock()
		s.persist(svc)
	}
}

// Get returns a snapshot for one installation (nil when unknown).
func (s *Supervisor) Get(id int64) *ServiceStatus {
	s.mu.Lock()
	svc := s.services[id]
	s.mu.Unlock()
	if svc == nil {
		return nil
	}
	return s.statusOf(svc)
}

// Start validates the request and starts (or returns) the supervised process.
func (s *Supervisor) Start(req StartRequest) (StartResponse, error) {
	if req.InstallationID <= 0 {
		return StartResponse{}, fmt.Errorf("installation_id is required")
	}
	if req.Revision < 0 {
		return StartResponse{}, fmt.Errorf("revision must be >= 0")
	}
	cmdLine := strings.TrimSpace(req.Command)
	if cmdLine == "" {
		return StartResponse{}, fmt.Errorf("command is required")
	}
	if len(cmdLine) > maxCommandBytes {
		return StartResponse{}, fmt.Errorf("command exceeds 64 KiB")
	}
	if len(req.Env) > maxEnvKeys {
		return StartResponse{}, fmt.Errorf("too many env keys (max %d)", maxEnvKeys)
	}
	env := make(map[string]string, len(req.Env))
	for k, v := range req.Env {
		if !execstage.IsEnvName(k) {
			return StartResponse{}, fmt.Errorf("env key %q is not a valid POSIX identifier", k)
		}
		if len(v) > maxEnvValueSize {
			return StartResponse{}, fmt.Errorf("env value for %q exceeds 32 KiB", k)
		}
		env[k] = v
	}
	if err := execstage.Validate(req.Files); err != nil {
		return StartResponse{}, err
	}
	if req.Limits.MemoryMB < 0 || req.Limits.MemoryMB > maxMemoryMB {
		return StartResponse{}, fmt.Errorf("invalid memory_mb")
	}
	if req.Limits.PIDs < 0 || req.Limits.PIDs > maxPIDs {
		return StartResponse{}, fmt.Errorf("invalid pids limit")
	}

	s.mu.Lock()
	svc := s.services[req.InstallationID]
	if svc == nil {
		svc = &service{dir: s.dirFor(req.InstallationID), st: persisted{ID: req.InstallationID}}
		s.services[req.InstallationID] = svc
	}
	s.mu.Unlock()

	svc.mu.Lock()
	if req.Revision < svc.st.Revision {
		svc.mu.Unlock()
		return StartResponse{}, fmt.Errorf("stale revision %d (current %d)", req.Revision, svc.st.Revision)
	}
	running := svc.st.PID > 0 && processMatches(svc.st.PID, svc.st.StartTicks) && svc.st.Status == StatusRunning && !svc.stopping
	if running && req.Revision == svc.st.Revision {
		st := s.statusOfLocked(svc)
		svc.mu.Unlock()
		return StartResponse{ServiceStatus: st, AlreadyRunning: true}, nil
	}
	svc.mu.Unlock()
	if running {
		// A newer revision replaces the workload: stop the old process group
		// first so the new code actually starts instead of being shadowed.
		if _, err := s.Stop(StopRequest{InstallationID: req.InstallationID, GraceSec: defaultGraceSec}); err != nil {
			return StartResponse{}, fmt.Errorf("stop previous revision: %w", err)
		}
	}
	svc.mu.Lock()
	svc.st.Revision = req.Revision
	svc.st.Name = strings.TrimSpace(req.Name)
	svc.st.Command = cmdLine
	svc.st.Env = env
	svc.st.AutoRestart = req.AutoRestart
	svc.st.Limits = req.Limits
	svc.st.Desired = "running"
	svc.st.Status = StatusStarting
	svc.stopping = false
	svc.mu.Unlock()

	if err := s.launch(svc, req.Files); err != nil {
		svc.mu.Lock()
		svc.st.Status = StatusFailed
		svc.st.LastError = err.Error()
		svc.mu.Unlock()
		s.persist(svc)
		return StartResponse{}, err
	}
	return StartResponse{ServiceStatus: *s.statusOf(svc)}, nil
}

func (s *Supervisor) launch(svc *service, files []execstage.File) error {
	svc.mu.Lock()
	st := svc.st
	svc.generation++
	gen := svc.generation
	svc.mu.Unlock()

	workDir := filepath.Join(svc.dir, "work")
	logDir := filepath.Join(svc.dir, "logs")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return fmt.Errorf("create work dir: %w", err)
	}
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	for _, f := range files {
		clean, err := cleanPath(f.Path)
		if err != nil {
			return err
		}
		dest := filepath.Join(workDir, filepath.FromSlash(clean))
		if !strings.HasPrefix(dest, workDir+string(os.PathSeparator)) {
			return fmt.Errorf("script path %q escapes the work directory", f.Path)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return fmt.Errorf("stage dir for %q: %w", f.Path, err)
		}
		if err := os.WriteFile(dest, []byte(f.Content), 0o755); err != nil {
			return fmt.Errorf("stage %q: %w", f.Path, err)
		}
	}

	stdoutPath := filepath.Join(logDir, "stdout.log")
	stderrPath := filepath.Join(logDir, "stderr.log")
	stdout, err := newRotatingWriter(stdoutPath, 2<<20)
	if err != nil {
		return fmt.Errorf("open stdout log: %w", err)
	}
	stderr, err := newRotatingWriter(stderrPath, 2<<20)
	if err != nil {
		stdout.Close()
		return fmt.Errorf("open stderr log: %w", err)
	}

	script := buildScript(st.Env, st.Limits, st.Command)
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Dir = workDir
	cmd.Env = append([]string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + workDir,
		"TMPDIR=" + workDir,
		"KS_APP_ID=" + fmt.Sprintf("%d", st.ID),
	}, flattenEnv(st.Env)...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		stdout.Close()
		stderr.Close()
		return fmt.Errorf("start process: %w", err)
	}
	pid := cmd.Process.Pid
	ticks := startTicks(pid)

	svc.mu.Lock()
	svc.cmd = cmd
	svc.st.PID = pid
	svc.st.StartTicks = ticks
	svc.st.StartedAt = time.Now().UTC().Format(time.RFC3339)
	svc.st.StoppedAt = ""
	svc.st.Status = StatusRunning
	svc.st.LastError = ""
	svc.mu.Unlock()
	s.persist(svc)

	go s.monitor(svc, cmd, gen, stdout, stderr)
	return nil
}

// monitor waits for an owned process to exit and records the real state.
func (s *Supervisor) monitor(svc *service, cmd *exec.Cmd, gen uint64, logs ...io.Closer) {
	err := cmd.Wait()
	exitCode := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			exitCode = -1
		}
	}
	for _, l := range logs {
		_ = l.Close()
	}
	s.afterExit(svc, gen, exitCode, err)
}

// adopt watches a process that outlived an edge restart (not our child).
func (s *Supervisor) adopt(svc *service) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		svc.mu.Lock()
		pid, ticks, gen := svc.st.PID, svc.st.StartTicks, svc.generation
		stopping := svc.stopping
		svc.mu.Unlock()
		if pid <= 0 || !processMatches(pid, ticks) {
			s.afterExit(svc, gen, 0, nil)
			return
		}
		_ = stopping
	}
}

func (s *Supervisor) afterExit(svc *service, gen uint64, exitCode int, waitErr error) {
	svc.mu.Lock()
	// A newer start/stop superseded this monitor.
	if svc.generation != gen {
		svc.mu.Unlock()
		return
	}
	wasStopping := svc.stopping || svc.st.Desired != "running"
	svc.st.PID = 0
	svc.st.StartTicks = 0
	svc.st.StoppedAt = time.Now().UTC().Format(time.RFC3339)
	svc.st.LastExitCode = exitCode
	if waitErr != nil && exitCode < 0 {
		svc.st.LastError = waitErr.Error()
	}
	autoRestart := svc.st.AutoRestart && !wasStopping
	if wasStopping {
		svc.st.Status = StatusStopped
	} else if exitCode == 0 {
		svc.st.Status = StatusStopped
	} else {
		svc.st.Status = StatusFailed
		if svc.st.LastError == "" {
			svc.st.LastError = fmt.Sprintf("process exited with code %d", exitCode)
		}
	}
	svc.mu.Unlock()
	s.persist(svc)
	if autoRestart && svc.st.Status == StatusFailed {
		go s.restartAfterExit(svc, gen)
	}
}

func (s *Supervisor) restartAfterExit(svc *service, gen uint64) {
	delays := []time.Duration{time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second}
	for _, d := range delays {
		time.Sleep(d)
		svc.mu.Lock()
		if svc.generation != gen || svc.st.Desired != "running" || !svc.st.AutoRestart {
			svc.mu.Unlock()
			return
		}
		if svc.st.PID > 0 && processMatches(svc.st.PID, svc.st.StartTicks) {
			svc.mu.Unlock()
			return
		}
		svc.st.Status = StatusStarting
		svc.st.RestartCount++
		// Re-stage files from the persisted copy on disk: the work dir is
		// persistent, so files are already there.
		cmdLine, env, limits := svc.st.Command, svc.st.Env, svc.st.Limits
		svc.mu.Unlock()
		workDir := filepath.Join(svc.dir, "work")
		logDir := filepath.Join(svc.dir, "logs")
		stdout, err := newRotatingWriter(filepath.Join(logDir, "stdout.log"), 2<<20)
		if err != nil {
			s.failRestart(svc, gen, err)
			return
		}
		stderr, err := newRotatingWriter(filepath.Join(logDir, "stderr.log"), 2<<20)
		if err != nil {
			stdout.Close()
			s.failRestart(svc, gen, err)
			return
		}
		cmd := exec.Command("/bin/sh", "-c", buildScript(env, limits, cmdLine))
		cmd.Dir = workDir
		cmd.Env = append([]string{
			"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			"HOME=" + workDir,
			"TMPDIR=" + workDir,
		}, flattenEnv(env)...)
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			stdout.Close()
			stderr.Close()
			s.failRestart(svc, gen, err)
			continue
		}
		svc.mu.Lock()
		if svc.generation != gen || svc.st.Desired != "running" {
			svc.mu.Unlock()
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
			_, _ = cmd.Process.Wait()
			stdout.Close()
			stderr.Close()
			return
		}
		svc.cmd = cmd
		svc.st.PID = cmd.Process.Pid
		svc.st.StartTicks = startTicks(cmd.Process.Pid)
		svc.st.StartedAt = time.Now().UTC().Format(time.RFC3339)
		svc.st.Status = StatusRunning
		svc.st.LastError = ""
		svc.mu.Unlock()
		s.persist(svc)
		go s.monitor(svc, cmd, gen, stdout, stderr)
		return
	}
	s.failRestart(svc, gen, fmt.Errorf("auto-restart budget exhausted"))
}

func (s *Supervisor) failRestart(svc *service, gen uint64, err error) {
	svc.mu.Lock()
	if svc.generation == gen && svc.st.Desired == "running" {
		svc.st.Status = StatusFailed
		svc.st.LastError = err.Error()
	}
	svc.mu.Unlock()
	s.persist(svc)
}

// Stop terminates the process group gracefully then forcefully.
func (s *Supervisor) Stop(req StopRequest) (ServiceStatus, error) {
	if req.InstallationID <= 0 {
		return ServiceStatus{}, fmt.Errorf("installation_id is required")
	}
	grace := req.GraceSec
	if grace <= 0 {
		grace = defaultGraceSec
	}
	if grace > maxGraceSec {
		grace = maxGraceSec
	}
	s.mu.Lock()
	svc := s.services[req.InstallationID]
	s.mu.Unlock()
	if svc == nil {
		return ServiceStatus{OK: true, ID: req.InstallationID, Status: StatusStopped}, nil
	}
	svc.mu.Lock()
	svc.st.Desired = "stopped"
	svc.stopping = true
	if svc.st.PID <= 0 || !processMatches(svc.st.PID, svc.st.StartTicks) {
		svc.st.Status = StatusStopped
		svc.st.PID = 0
		svc.st.StartTicks = 0
		svc.st.StoppedAt = time.Now().UTC().Format(time.RFC3339)
		svc.mu.Unlock()
		s.persist(svc)
		return *s.statusOf(svc), nil
	}
	pid := svc.st.PID
	svc.st.Status = StatusStopping
	svc.generation++
	svc.mu.Unlock()
	s.persist(svc)

	// Negative pid signals the whole process group (Setpgid above), so
	// wrapper shells and their children all receive the signal.
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	deadline := time.Now().Add(time.Duration(grace) * time.Second)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if processAlive(pid) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		for i := 0; i < 20 && processAlive(pid); i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	svc.mu.Lock()
	svc.st.PID = 0
	svc.st.StartTicks = 0
	svc.st.Status = StatusStopped
	svc.st.StoppedAt = time.Now().UTC().Format(time.RFC3339)
	svc.stopping = false
	svc.mu.Unlock()
	s.persist(svc)
	return *s.statusOf(svc), nil
}

// Delete stops the service and removes its persistent directory.
func (s *Supervisor) Delete(req DeleteRequest) error {
	if req.InstallationID <= 0 {
		return fmt.Errorf("installation_id is required")
	}
	if _, err := s.Stop(StopRequest{InstallationID: req.InstallationID, GraceSec: defaultGraceSec}); err != nil {
		return err
	}
	s.mu.Lock()
	svc := s.services[req.InstallationID]
	delete(s.services, req.InstallationID)
	s.mu.Unlock()
	dir := s.dirFor(req.InstallationID)
	if svc != nil {
		dir = svc.dir
	}
	return os.RemoveAll(dir)
}

// Logs returns a bounded tail of one stream.
func (s *Supervisor) Logs(req LogsRequest) (LogsResponse, error) {
	stream := strings.ToLower(strings.TrimSpace(req.Stream))
	if stream == "" {
		stream = "stdout"
	}
	if stream != "stdout" && stream != "stderr" {
		return LogsResponse{}, fmt.Errorf("stream must be stdout or stderr")
	}
	tail := req.TailBytes
	if tail <= 0 {
		tail = 64 << 10
	}
	if tail > maxLogTail {
		tail = maxLogTail
	}
	s.mu.Lock()
	svc := s.services[req.InstallationID]
	s.mu.Unlock()
	dir := s.dirFor(req.InstallationID)
	if svc != nil {
		dir = svc.dir
	}
	path := filepath.Join(dir, "logs", stream+".log")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return LogsResponse{OK: true, Stream: stream, Data: "", Size: 0}, nil
		}
		return LogsResponse{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return LogsResponse{}, err
	}
	size := info.Size()
	start := int64(0)
	truncated := false
	if size > int64(tail) {
		start = size - int64(tail)
		truncated = true
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return LogsResponse{}, err
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(tail)))
	if err != nil {
		return LogsResponse{}, err
	}
	return LogsResponse{OK: true, Stream: stream, Data: strings.ToValidUTF8(string(b), "\uFFFD"), Size: size, Truncated: truncated}, nil
}

// Shutdown intentionally leaves supervised processes running so a planned
// edge restart is transparent: the new edge process adopts them via load().
func (s *Supervisor) Shutdown() {}

func (s *Supervisor) statusOf(svc *service) *ServiceStatus {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	st := s.statusOfLocked(svc)
	return &st
}

func (s *Supervisor) statusOfLocked(svc *service) ServiceStatus {
	st := svc.st
	status := st.Status
	if st.PID > 0 && !processMatches(st.PID, st.StartTicks) {
		if st.Status == StatusRunning || st.Status == StatusStarting {
			status = StatusStopped
		}
	}
	var uptime int64
	if started, err := time.Parse(time.RFC3339, st.StartedAt); err == nil && status == StatusRunning {
		uptime = int64(time.Since(started).Seconds())
	}
	stdoutSize, stderrSize := int64(0), int64(0)
	if fi, err := os.Stat(filepath.Join(svc.dir, "logs", "stdout.log")); err == nil {
		stdoutSize = fi.Size()
	}
	if fi, err := os.Stat(filepath.Join(svc.dir, "logs", "stderr.log")); err == nil {
		stderrSize = fi.Size()
	}
	return ServiceStatus{
		OK: true, ID: st.ID, Status: status, PID: st.PID, Revision: st.Revision,
		StartedAt: st.StartedAt, StoppedAt: st.StoppedAt, UptimeSec: uptime,
		LastExitCode: st.LastExitCode, LastError: st.LastError,
		AutoRestart: st.AutoRestart, RestartCount: st.RestartCount,
		LogBytesStdout: stdoutSize, LogBytesStderr: stderrSize,
	}
}

func (s *Supervisor) persist(svc *service) {
	svc.mu.Lock()
	st := svc.st
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	svc.st.UpdatedAt = st.UpdatedAt
	svc.mu.Unlock()
	if err := os.MkdirAll(svc.dir, 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	tmp := filepath.Join(svc.dir, "state.json.tmp")
	final := filepath.Join(svc.dir, "state.json")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, final)
}

func buildScript(env map[string]string, limits Limits, command string) string {
	var b strings.Builder
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString("export ")
		b.WriteString(k)
		b.WriteString("='")
		b.WriteString(strings.ReplaceAll(env[k], "'", "'\\''"))
		b.WriteString("'\n")
	}
	if limits.MemoryMB > 0 {
		b.WriteString(fmt.Sprintf("ulimit -v %d 2>/dev/null || true\n", limits.MemoryMB*1024))
	}
	if limits.PIDs > 0 {
		b.WriteString(fmt.Sprintf("ulimit -u %d 2>/dev/null || true\n", limits.PIDs))
	}
	b.WriteString(command)
	return b.String()
}

func flattenEnv(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

func cleanPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("file path is required")
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") ||
		strings.Contains(clean, "/../") || strings.ContainsRune(clean, 0) {
		return "", fmt.Errorf("file path %q escapes the work directory", p)
	}
	return clean, nil
}

// startTicks reads the kernel start time of a process for identity checks.
func startTicks(pid int) uint64 {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	s := string(raw)
	// Field 22 (1-based). The comm field (2) may contain spaces; find the
	// closing parenthesis first.
	idx := strings.LastIndex(s, ")")
	if idx < 0 || idx+2 >= len(s) {
		return 0
	}
	fields := strings.Fields(s[idx+2:])
	// After comm+state, fields[0] is state (field 3), so starttime (field
	// 22) is fields[19].
	if len(fields) < 20 {
		return 0
	}
	var ticks uint64
	_, _ = fmt.Sscanf(fields[19], "%d", &ticks)
	return ticks
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func processMatches(pid int, ticks uint64) bool {
	if !processAlive(pid) {
		return false
	}
	if ticks == 0 {
		return true
	}
	return startTicks(pid) == ticks
}

type rotatingWriter struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
	max  int64
}

func newRotatingWriter(path string, max int64) (*rotatingWriter, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	fi, _ := f.Stat()
	var size int64
	if fi != nil {
		size = fi.Size()
	}
	return &rotatingWriter{path: path, f: f, size: size, max: max}, nil
}

func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size+int64(len(p)) > w.max {
		_ = w.f.Close()
		_ = os.Rename(w.path, w.path+".1")
		f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return 0, err
		}
		w.f = f
		w.size = 0
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

func (s *Supervisor) handleStart(w http.ResponseWriter, r *http.Request, token string) {
	var req StartRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, StartResponse{ServiceStatus: ServiceStatus{Error: err.Error()}})
		return
	}
	if !tokenOK(token, req.Token) {
		writeJSON(w, http.StatusUnauthorized, StartResponse{ServiceStatus: ServiceStatus{Error: "invalid token"}})
		return
	}
	resp, err := s.Start(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, StartResponse{ServiceStatus: ServiceStatus{OK: false, ID: req.InstallationID, Error: err.Error()}})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Supervisor) handleStop(w http.ResponseWriter, r *http.Request, token string) {
	var req StopRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ServiceStatus{Error: err.Error()})
		return
	}
	if !tokenOK(token, req.Token) {
		writeJSON(w, http.StatusUnauthorized, ServiceStatus{Error: "invalid token"})
		return
	}
	st, err := s.Stop(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ServiceStatus{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Supervisor) handleStatus(w http.ResponseWriter, r *http.Request, token string) {
	var req StatusRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ServiceStatus{Error: err.Error()})
		return
	}
	if !tokenOK(token, req.Token) {
		writeJSON(w, http.StatusUnauthorized, ServiceStatus{Error: "invalid token"})
		return
	}
	st := s.Get(req.InstallationID)
	if st == nil {
		st = &ServiceStatus{OK: true, ID: req.InstallationID, Status: StatusStopped}
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Supervisor) handleLogs(w http.ResponseWriter, r *http.Request, token string) {
	var req LogsRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, LogsResponse{Error: err.Error()})
		return
	}
	if !tokenOK(token, req.Token) {
		writeJSON(w, http.StatusUnauthorized, LogsResponse{Error: "invalid token"})
		return
	}
	resp, err := s.Logs(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, LogsResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Supervisor) handleDelete(w http.ResponseWriter, r *http.Request, token string) {
	var req DeleteRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ServiceStatus{Error: err.Error()})
		return
	}
	if !tokenOK(token, req.Token) {
		writeJSON(w, http.StatusUnauthorized, ServiceStatus{Error: "invalid token"})
		return
	}
	if err := s.Delete(req); err != nil {
		writeJSON(w, http.StatusInternalServerError, ServiceStatus{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ServiceStatus{OK: true, ID: req.InstallationID, Status: "deleted"})
}

// Handler returns the token-gated /api/edge/apps/* surface.
func Handler(token string, sup *Supervisor) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/api/edge/apps/start":
			sup.handleStart(w, r, token)
		case "/api/edge/apps/stop":
			sup.handleStop(w, r, token)
		case "/api/edge/apps/status":
			sup.handleStatus(w, r, token)
		case "/api/edge/apps/logs":
			sup.handleLogs(w, r, token)
		case "/api/edge/apps/delete":
			sup.handleDelete(w, r, token)
		default:
			http.NotFound(w, r)
		}
	})
}

func decode(r *http.Request, out any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, execstage.MaxRequestBytes))
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}
	return nil
}

func tokenOK(want, got string) bool {
	if want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
