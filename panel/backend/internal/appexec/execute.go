// Package appexec is the durable application execution engine.
//
// The HTTP handler validates a run request and writes a queued
// application_runs row (plus the sealed env needed to execute it). This
// package's worker claims queued rows with a lease, executes them on the
// selected target (edge node / local node / panel shell), polls the cancel
// flag while the call is open, renews the lease for long runs and either
// completes the row or requeues it for retry. The same payload builder and
// limits are shared with the HTTP layer through internal/appspec, so create,
// run and execute can never validate differently.
package appexec

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/example/kspanel/internal/appspec"
	"github.com/example/kspanel/internal/edge"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/secretbox"
)

// Run output/timeout limits (mirror the migration defaults and edge clamp).
const (
	MaxOutputBytes = appspec.MaxRunOutputBytes
	DefaultTimeout = 300
	MinTimeout     = 5
	MaxTimeout     = 1800
	MaxEnvKeys     = appspec.MaxEnvKeys
	retryBaseDelay = 30 * time.Second
	maxRetryDelay  = 5 * time.Minute
)

// BuildRunPayload validates the stored manifest and materialises the staged
// files, command line and env for one execution. Env precedence:
// config_schema defaults < saved application env < overrides (the sealed
// per-run env computed at enqueue time).
func BuildRunPayload(app *models.Application, overrides map[string]string) ([]edge.ExecFile, string, map[string]string, error) {
	if app == nil {
		return nil, "", nil, fmt.Errorf("application is required")
	}
	env := map[string]string{}
	fields, err := appspec.ParseConfigSchema(app.ConfigSchema)
	if err != nil {
		return nil, "", nil, err
	}
	for _, f := range fields {
		if f.Key == "" || len(f.Default) == 0 || string(f.Default) == "null" {
			continue
		}
		var s string
		if err := json.Unmarshal(f.Default, &s); err != nil {
			var n json.Number
			if nerr := json.Unmarshal(f.Default, &n); nerr != nil {
				continue
			}
			s = n.String()
		}
		env[f.Key] = s
	}
	if len(app.Env) > 0 {
		var saved map[string]string
		if err := json.Unmarshal(app.Env, &saved); err == nil {
			for k, v := range saved {
				env[k] = v
			}
		}
	}
	for k, v := range overrides {
		env[k] = v
	}
	wireEnv, err := appspec.ValidateEnv(env)
	if err != nil {
		return nil, "", nil, err
	}

	parsed, err := appspec.ParseFiles(app.Files)
	if err != nil {
		return nil, "", nil, err
	}
	files := make([]edge.ExecFile, 0, len(parsed))
	for _, f := range parsed {
		files = append(files, edge.ExecFile{Path: f.Path, Content: f.Content})
	}
	cmd, err := appspec.RuntimeCommand(app.Runtime, app.Entrypoint, parsed)
	if err != nil {
		return nil, "", nil, err
	}
	if len(cmd) > appspec.MaxCommandBytes {
		return nil, "", nil, fmt.Errorf("command exceeds 64 KiB")
	}
	return files, cmd, wireEnv, nil
}

// SealEnv serialises + encrypts the final run env. The wire/storage format is
// base64(nonce||ciphertext) using the panel master key.
func SealEnv(env map[string]string) (string, error) {
	raw, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	sealed, err := secretbox.Seal(raw)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// OpenEnv reverses SealEnv. Empty input is an empty env (legacy rows).
func OpenEnv(sealed string) (map[string]string, error) {
	out := map[string]string{}
	if strings.TrimSpace(sealed) == "" {
		return out, nil
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, fmt.Errorf("run environment is corrupt")
	}
	clear, err := secretbox.Open(raw)
	if err != nil {
		return nil, fmt.Errorf("run environment could not be decrypted (master key changed?)")
	}
	if err := json.Unmarshal(clear, &out); err != nil {
		return nil, fmt.Errorf("run environment is corrupt")
	}
	return out, nil
}

// Result is the outcome of one execution attempt.
type Result struct {
	Stdout    string
	Stderr    string
	ExitCode  int
	Err       error
	NodeID    int64
	NodeName  string
	Cancelled bool
}

// Executor dispatches a single run. It opens its own short-lived edge
// connections but reuses the worker's DB handle for cancel polling.
type Executor struct {
	DB *sql.DB
}

// Execute runs one claimed row. The caller owns status/retry persistence.
func (e *Executor) Execute(ctx context.Context, run *models.ApplicationRun, app *models.Application, env map[string]string, files []edge.ExecFile, cmd string) Result {
	if run == nil || app == nil {
		return Result{Err: fmt.Errorf("run and application are required")}
	}
	runKey := fmt.Sprintf("apprun-%d", run.ID)
	ctx, cancel := context.WithTimeout(ctx, time.Duration(run.TimeoutSec+30)*time.Second)
	defer cancel()
	var cancelled atomic.Bool
	watchDone := make(chan struct{})
	go watchCancel(ctx, e.DB, run.ID, &cancelled, cancel, watchDone)
	defer func() { close(watchDone) }()

	switch run.Target {
	case models.AppRunTargetNode:
		return e.runOnNode(ctx, run.NodeID, run.ExecMode, run.Workload, cmd, files, env, run.TimeoutSec, runKey, &cancelled)
	case models.AppRunTargetPanel:
		nodeID, nodeName, dialed, res := e.runOnLocalNode(ctx, run.ExecMode, run.Workload, cmd, files, env, run.TimeoutSec, runKey, &cancelled)
		if dialed {
			res.NodeID, res.NodeName = nodeID, nodeName
			return res
		}
		if run.ExecMode == models.AppExecModeHost {
			return runOnPanelShell(ctx, cmd, files, env, &cancelled)
		}
		return Result{Err: fmt.Errorf("container/VM runs on the panel host need a local node — set one up with: ./kspanel setup:localnode")}
	default:
		return Result{Err: fmt.Errorf("unsupported target %q", run.Target)}
	}
}

// watchCancel polls the durable cancel flag and signals the in-flight call.
func watchCancel(ctx context.Context, db *sql.DB, runID int64, cancelled *atomic.Bool, cancelLocal context.CancelFunc, done <-chan struct{}) {
	if db == nil {
		return
	}
	repo := repository.NewApplicationRepository(db)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			if repo.IsRunCancelRequested(runID) {
				cancelled.Store(true)
				cancelLocal()
				return
			}
		}
	}
}

func (e *Executor) runOnNode(ctx context.Context, nodeID int64, mode, workload, cmd string, files []edge.ExecFile, env map[string]string, timeout int, runKey string, cancelled *atomic.Bool) Result {
	nodeRepo := repository.NewNodeRepository(e.DB)
	node, err := nodeRepo.GetNode(nodeID)
	if err != nil {
		return Result{Err: fmt.Errorf("node not found (id %d)", nodeID)}
	}
	token, err := nodeRepo.PlainToken(node.ID)
	if err != nil || token == "" {
		return Result{Err: fmt.Errorf("edge token unavailable for node %q — rotate the token or re-create the node", node.Name)}
	}
	client := edge.NewWithTimeout(*node, token, time.Duration(timeout+30)*time.Second)
	return execOnClient(ctx, client, mode, workload, cmd, files, env, timeout, runKey, cancelled, node.ID, node.Name)
}

func (e *Executor) runOnLocalNode(ctx context.Context, mode, workload, cmd string, files []edge.ExecFile, env map[string]string, timeout int, runKey string, cancelled *atomic.Bool) (int64, string, bool, Result) {
	nodeRepo := repository.NewNodeRepository(e.DB)
	nodes, err := nodeRepo.ListNodes()
	if err != nil {
		return 0, "", false, Result{Err: fmt.Errorf("list nodes: %w", err)}
	}
	var local *models.Node
	for i := range nodes {
		if isLocalNode(&nodes[i]) {
			local = &nodes[i]
			break
		}
	}
	if local == nil {
		return 0, "", false, Result{}
	}
	token, terr := nodeRepo.PlainToken(local.ID)
	if terr != nil || token == "" {
		return local.ID, local.Name, true, Result{Err: fmt.Errorf("local node %q has no usable token — re-run ./kspanel setup:localnode", local.Name)}
	}
	client := edge.NewWithTimeout(*local, token, time.Duration(timeout+30)*time.Second)
	res := execOnClient(ctx, client, mode, workload, cmd, files, env, timeout, runKey, cancelled, local.ID, local.Name)
	return local.ID, local.Name, true, res
}

func execOnClient(ctx context.Context, client *edge.Client, mode, workload, cmd string, files []edge.ExecFile, env map[string]string, timeout int, runKey string, cancelled *atomic.Bool, nodeID int64, nodeName string) Result {
	if runKey != "" {
		// The watcher cancels ctx when the durable cancel flag is set; also
		// tell the edge explicitly so the process group is killed even if
		// the HTTP connection lingers.
		go func() {
			<-ctx.Done()
			if !cancelled.Load() {
				return
			}
			cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer ccancel()
			_, _ = client.CancelExec(cctx, runKey)
		}()
	}
	if mode == models.AppExecModeHost {
		resp, err := client.HostExecCtx(ctx, edge.HostExecRequest{
			Command: cmd, Files: files, Env: env, TimeoutSec: timeout, RunKey: runKey,
		})
		return Result{Stdout: resp.Stdout, Stderr: resp.Stderr, ExitCode: resp.ExitCode, Err: err,
			NodeID: nodeID, NodeName: nodeName, Cancelled: cancelled.Load()}
	}
	resp, err := client.ExecCtx(ctx, edge.ExecRequest{
		Kind: mode, Name: workload, Command: cmd, Files: files, Env: env, TimeoutSec: timeout, RunKey: runKey,
	})
	return Result{Stdout: resp.Stdout, Stderr: resp.Stderr, ExitCode: resp.ExitCode, Err: err,
		NodeID: nodeID, NodeName: nodeName, Cancelled: cancelled.Load()}
}

// runOnPanelShell is the no-local-node fallback for host-mode panel runs.
// It stages files into a temp dir and runs them with a minimal environment.
func runOnPanelShell(ctx context.Context, cmd string, files []edge.ExecFile, env map[string]string, cancelled *atomic.Bool) Result {
	stage, err := os.MkdirTemp("", "ksapp-")
	if err != nil {
		return Result{Err: fmt.Errorf("create staging dir: %w", err)}
	}
	defer os.RemoveAll(stage)
	for _, f := range files {
		clean, cerr := appspec.CleanRelativePath(f.Path)
		if cerr != nil {
			return Result{Err: cerr}
		}
		dest := filepath.Join(stage, filepath.FromSlash(clean))
		if !strings.HasPrefix(dest, stage+string(os.PathSeparator)) {
			return Result{Err: fmt.Errorf("script path %q escapes the staging directory", f.Path)}
		}
		if mkErr := os.MkdirAll(filepath.Dir(dest), 0o755); mkErr != nil {
			return Result{Err: fmt.Errorf("stage dir for %q: %w", f.Path, mkErr)}
		}
		if wErr := os.WriteFile(dest, []byte(f.Content), 0o755); wErr != nil {
			return Result{Err: fmt.Errorf("stage %q: %w", f.Path, wErr)}
		}
	}
	shCmd := exec.CommandContext(ctx, "/bin/sh", "-c", cmd)
	shCmd.Dir = stage
	shCmd.Env = append([]string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + stage,
		"TMPDIR=" + stage,
	}, flattenEnv(env)...)
	stdout, perr := shCmd.StdoutPipe()
	if perr != nil {
		return Result{Err: perr}
	}
	stderr, perr := shCmd.StderrPipe()
	if perr != nil {
		return Result{Err: perr}
	}
	if serr := shCmd.Start(); serr != nil {
		return Result{Err: fmt.Errorf("start shell: %w", serr)}
	}
	type readResult struct {
		b   []byte
		err error
	}
	stdoutCh := make(chan readResult, 1)
	stderrCh := make(chan readResult, 1)
	go func() { b, e := io.ReadAll(stdout); stdoutCh <- readResult{b, e} }()
	go func() { b, e := io.ReadAll(stderr); stderrCh <- readResult{b, e} }()
	outRes := <-stdoutCh
	errRes := <-stderrCh
	exitCode := 0
	var runErr error
	if werr := shCmd.Wait(); werr != nil {
		if ee, ok := werr.(*exec.ExitError); ok && ee.ExitCode() >= 0 {
			exitCode = ee.ExitCode()
		} else if ctx.Err() != nil {
			errRes.b = append(errRes.b, []byte("\nrun exceeded the timeout and was killed")...)
			exitCode = 124
		} else {
			runErr = werr
			exitCode = -1
		}
	}
	if outRes.err != nil {
		runErr = outRes.err
	}
	if errRes.err != nil && runErr == nil {
		runErr = errRes.err
	}
	return Result{Stdout: string(outRes.b), Stderr: string(errRes.b), ExitCode: exitCode, Err: runErr,
		Cancelled: cancelled.Load()}
}

func flattenEnv(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

// TruncateOutput bounds a captured stream and never cuts a UTF-8 sequence in
// half (MySQL/Postgres reject broken TEXT).
func TruncateOutput(s string) string {
	if len(s) <= MaxOutputBytes {
		return s
	}
	cut := s[:MaxOutputBytes]
	for i := 0; i < utf8.UTFMax && len(cut) > 0; i++ {
		r, size := utf8.DecodeLastRuneInString(cut)
		if r == utf8.RuneError && size == 1 {
			cut = cut[:len(cut)-1]
			continue
		}
		break
	}
	return cut
}

// isLocalNode mirrors handlers.isLocalNode: explicit local_* connection
// modes win, then loopback address sniffing covers legacy direct rows.
func isLocalNode(n *models.Node) bool {
	if n == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(n.ConnectionMode)) {
	case "local_port", "local_wss", "local_both":
		return true
	case "reverse_tunnel":
		return false
	}
	addr := strings.TrimSpace(n.Address)
	if strings.HasPrefix(addr, "127.") || strings.HasPrefix(addr, "localhost:") || addr == "localhost" {
		return true
	}
	return addr == "::1" || strings.HasPrefix(addr, "::1:") || strings.HasPrefix(addr, "[::1]")
}

// RetryDelay is the exponential-ish backoff used between attempts.
func RetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := retryBaseDelay * time.Duration(attempt)
	if d > maxRetryDelay {
		d = maxRetryDelay
	}
	return d
}
