package drivers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/creack/pty"
)

// kvm wraps the `virsh` + `virt-install` CLIs. virt-install builds the
// domain at deploy; subsequent lifecycle uses virsh only. If only one of
// the tools is on PATH we surface that in the error message so the
// operator can install the missing CLI.
type kvm struct{}

func newKVM() Driver { return &kvm{} }

func (d *kvm) Name() string { return "kvm" }

func (d *kvm) Capabilities() DriverCapabilities {
	return DriverCapabilities{
		CPULimit:         true,
		MemoryLimit:      true,
		DiskLimit:        true,
		PIDsLimit:        false,
		PortMapping:      false, // No live port reconciliation
		NetworkIsolation: true,
		ProcessIsolation: true,  // Full VM isolation
		FilesystemIsolation: true,
		SnapshotCreate:   true,
		SnapshotRestore:  true,
		SnapshotDelete:   true,
		SnapshotExport:   false, // Not implemented
		TrustedOnly:      false,
		Limitations: []string{
			"Full hardware virtualization (strongest isolation)",
			"CPU/memory/disk set at deploy (virt-install), not dynamically adjustable",
			"No live port mapping updates",
			"Guest agent (qemu-guest-agent) required for Exec/Files/Metrics",
			"PIDs limit not supported",
			"Snapshot export to tar not implemented",
		},
	}
}

// Attach is not implemented for KVM: there is no guest-main-process
// stdio bridge wired yet. Fail closed so a startup console pane shows
// a clear error instead of a dead shell.
func (d *kvm) Attach(_ context.Context, _ string) (*ExecSession, error) {
	return nil, fmt.Errorf("console attach is not supported for kvm instances (docker only)")
}

func (d *kvm) Deploy(ctx context.Context, name string, cfg map[string]any) (Result, error) {
	if err := binMissing("virt-install"); err != nil {
		return Result{}, err
	}
	args, err := buildKVMDeployArgs(name, cfg)
	if err != nil {
		return Result{}, err
	}
	if _, err := asExec(ctx, "", "virt-install", args...); err != nil {
		return Result{}, err
	}
	return Result{ExternalID: name, Status: "stopped"}, nil // --noreboot leaves it off
}

// buildKVMDeployArgs turns the merged template spec the panel hands us into
// the `virt-install` argv. It is factored out of Deploy so the alias
// resolution + empty-flag skipping logic the five-driver "template →
// instance" flow depends on is unit-testable without shelling out to
// virt-install.
//
// Field-name aliases:
//
//   - vcpus: top-level "vcpus" (driver-native) OR "cpus" (the shared-spec
//     key the builtin "ubuntu-vm" template + multipass use). The original
//     driver only read "vcpus", so the builtin template silently deployed
//     with vcpus=1 instead of the operator's chosen "cpus": 2. We accept
//     both shapes — driver-native wins when both are set.
//   - disk: top-level "disk_size" (driver-native) OR "disk" (shared-spec).
//     virt-install's `--disk size=N` interprets N as gigabytes; strip a
//     trailing "G"/"g" the operator may have typed (the shared spec uses
//     "20G") so we don't pass `--disk size=20G`, which older libvirt
//     rejects with "could not convert size".
//
// Empty-flag skipping:
//
//   - `--network ""` was previously always emitted, which virt-install
//     rejects when the operator didn't configure a network. We now omit
//     the flag entirely when unset, letting virt-install fall back to its
//     default network (matches `virsh start` semantics).
//   - `--os-variant ""` is replaced with `--os-variant auto` so libosinfo
//     picks a reasonable default when the operator didn't restrict it.
//     The args slice is now built linearly so every<field, value> pair is
//     in one place — the previous "rebuild the whole slice if osv is
//     empty" pattern duplicated every flag, which silently dropped new
//     settings any future operator added.
func buildKVMDeployArgs(name string, cfg map[string]any) ([]string, error) {
	image, _ := cfg["image"].(string)
	if image == "" {
		return nil, fmt.Errorf("kvm: image (install media path or URL) is required")
	}
	ram := anyToString(cfg["memory"]) // MB or expressed string
	if ram == "" {
		ram = "1024"
	}
	// vcpus with a "cpus" alias — the shared spec/builtin "ubuntu-vm"
	// template spells it "cpus" (matching multipass); accept both so the
	// same canned spec deploys via KVM without silent defaults.
	vcpus := anyToString(cfg["vcpus"])
	if vcpus == "" {
		vcpus = anyToString(cfg["cpus"])
	}
	if vcpus == "" {
		vcpus = "1"
	}
	// disk with a "disk" alias — same rationale. virt-install's
	// `--disk size=N` accepts N as a GB magnitude; strip a trailing
	// "G"/"g" so "20G" (the shared spec) doesn't reach virt-install as
	// `--disk size=20G` (which older libvirt's parser rejects).
	disk := anyToString(cfg["disk_size"])
	if disk == "" {
		disk = anyToString(cfg["disk"])
	}
	if disk == "" {
		disk = "20"
	}
	disk = strings.TrimSuffix(strings.TrimSuffix(disk, "G"), "g")

	osv := anyToString(cfg["os_variant"]) // e.g. ubuntu22.04
	args := []string{
		"--name", name,
		"--ram", ram,
		"--vcpus", vcpus,
		"--disk", fmt.Sprintf("size=%s", disk),
		"--cdrom", image, // operator may also pre-stage a volume and switch this
		"--import",   // skip the interactive install wizard
		"--noreboot", // don't auto-start; we'll explicitly `virsh start`
		// Give every new domain a QEMU guest agent channel. Non-TTY Exec
		// (automation, install steps, File Manager) runs through the guest
		// agent; without this channel `virsh qemu-agent-command` cannot
		// reach the guest even when qemu-guest-agent is installed there.
		"--channel", "unix,target.type=virtio,target.name=org.qemu.guest_agent.0",
	}
	// virt-install requires --os-variant — fall back to "auto" so
	// libosinfo picks something reasonable when the operator didn't
	// specify. We NEVER pass `--os-variant ""` (the parser rejects it).
	if osv != "" {
		args = append(args, "--os-variant", osv)
	} else {
		args = append(args, "--os-variant", "auto")
	}
	// Only emit --network when the operator provided a value — an empty
	// `--network ""` is invalid syntax virt-install refuses with
	// " network configuration is missing 'NETWORK' or 'BRIDGE'".
	if net := anyToString(cfg["network"]); net != "" {
		args = append(args, "--network", net)
	}
	return args, nil
}

func (d *kvm) Start(ctx context.Context, name string) (Result, error) {
	if err := binMissing("virsh"); err != nil {
		return Result{}, err
	}
	if _, err := asExec(ctx, "", "virsh", "start", name); err != nil {
		return Result{}, err
	}
	return Result{ExternalID: name, Status: "running"}, nil
}

func (d *kvm) Status(ctx context.Context, name string) (Result, error) {
	if err := binMissing("virsh"); err != nil {
		return Result{}, err
	}
	out, err := asExec(ctx, "", "virsh", "domstate", "--domain", name)
	if err != nil {
		if isNotFoundErr(err) {
			return Result{ExternalID: name, Status: "not_found"}, nil
		}
		return Result{}, err
	}
	s := strings.TrimSpace(out)
	low := strings.ToLower(s)
	switch low {
	case "running":
		s = "running"
	case "shut off", "shutoff", "shut_off":
		s = "stopped"
	case "paused":
		s = "paused"
	case "in shutdown":
		s = "stopping"
	default:
		s = low
	}
	return Result{ExternalID: name, Status: s}, nil
}

func (d *kvm) Stop(ctx context.Context, name string) (Result, error) {
	if err := binMissing("virsh"); err != nil {
		return Result{}, err
	}
	if _, err := asExec(ctx, "", "virsh", "shutdown", name); err != nil {
		if !isAlreadyStoppedErr(err) {
			return Result{}, err
		}
	}
	return Result{ExternalID: name, Status: "stopped"}, nil
}

// Kill force-powers-off a domain (virsh destroy ≈ pulling the plug),
// where Stop asks the guest OS to shut down cleanly first. Idempotent
// like Stop: destroying a domain that isn't running reports stopped.
func (d *kvm) Kill(ctx context.Context, name string) (Result, error) {
	if err := binMissing("virsh"); err != nil {
		return Result{}, err
	}
	if _, err := asExec(ctx, "", "virsh", "destroy", name); err != nil {
		if !isAlreadyStoppedErr(err) {
			return Result{}, err
		}
	}
	return Result{ExternalID: name, Status: "stopped"}, nil
}

func (d *kvm) Destroy(ctx context.Context, name string) (Result, error) {
	if err := binMissing("virsh"); err != nil {
		return Result{}, err
	}
	// Undefine + remove storage. The disk management is intentionally
	// conservative – we delete the "vda" volume tied to the domain so a
	// re-deploy with the same name doesn't collide.
	if _, err := asExec(ctx, "", "virsh", "destroy", name); err != nil {
		// Destroy fails if the domain isn't running; that's fine.
	}
	// Idempotent like docker.Destroy: undefining an already-undefined
	// domain reports destroyed so a panel retry after a manual
	// `virsh undefine` doesn't surface a bogus failure.
	if _, err := asExec(ctx, "", "virsh", "undefine", "--remove-all-storage", name); err != nil {
		if !isNotFoundErr(err) {
			return Result{}, err
		}
	}
	return Result{ExternalID: name, Status: "destroyed"}, nil
}

// Exec runs commands inside the guest. The TTY path keeps the interactive
// `virsh console` bridge the terminal page uses (cloud images expose ttyS0
// by default). The non-TTY path goes through the QEMU guest agent so one-shot
// commands (automation, install steps, page actions, File Manager) can run
// with captured stdout/stderr instead of being injected into a serial console
// that never executes them.
func (d *kvm) Exec(ctx context.Context, name string, tty bool, cols, rows int, command []string) (*ExecSession, error) {
	if err := binMissing("virsh"); err != nil {
		return nil, err
	}
	if !tty {
		return d.execGuestAgent(ctx, name, command)
	}

	cmd := exec.CommandContext(ctx, "virsh", "console", name)
	size := &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}
	master, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return nil, fmt.Errorf("virsh console: %w", err)
	}
	resize := func(c, r int) error {
		if c <= 0 || r <= 0 {
			return nil
		}
		return pty.Setsize(master, &pty.Winsize{Cols: uint16(c), Rows: uint16(r)})
	}
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	wait := func() (int, error) {
		err := <-waitCh
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode(), err
			}
			return -1, err
		}
		return 0, nil
	}
	return &ExecSession{
		Stdin: master, Stdout: master, Stderr: master,
		Resize: resize, Wait: wait,
		Close: func() error { return master.Close() },
	}, nil
}

// guestAgentCommandTimeout bounds one virsh qemu-agent-command round-trip.
// The guest agent executes commands asynchronously, so guest-exec itself
// returns quickly; the longer budget covers a busy agent or a momentarily
// unreachable libvirt socket without pinning the edge goroutine forever.
const (
	guestAgentCommandTimeout = 30 * time.Second
	guestAgentPollInterval   = 100 * time.Millisecond
	guestAgentFileChunk      = 1 << 20 // 1 MiB per guest-file-* request
)

// guestAgent sends one QEMU Guest Agent protocol command through libvirt and
// unwraps the {"return": ...} / {"error": ...} envelope. virsh prints the raw
// reply on stdout; we locate the JSON object because libvirt may prepend
// warnings (e.g. "Domain is not running") to it.
func (d *kvm) guestAgent(ctx context.Context, name string, timeout time.Duration, command any) (json.RawMessage, error) {
	payload, err := json.Marshal(command)
	if err != nil {
		return nil, fmt.Errorf("kvm guest agent request: %w", err)
	}
	secs := int(timeout / time.Second)
	if secs < 1 {
		secs = 1
	}
	out, err := asExec(ctx, "", "virsh", "qemu-agent-command", name, "--timeout", strconv.Itoa(secs), string(payload))
	if err != nil {
		return nil, fmt.Errorf("kvm guest agent unavailable (install qemu-guest-agent in the guest and add the org.qemu.guest_agent.0 virtio channel): %w", err)
	}
	start := strings.Index(out, "{")
	end := strings.LastIndex(out, "}")
	if start < 0 || end < start {
		return nil, fmt.Errorf("kvm guest agent returned an unrecognized reply: %s", strings.TrimSpace(out))
	}
	var envelope struct {
		Return json.RawMessage `json:"return"`
		Error  *struct {
			Class string `json:"class"`
			Desc  string `json:"desc"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(out[start:end+1]), &envelope); err != nil {
		return nil, fmt.Errorf("kvm guest agent reply: %w", err)
	}
	if envelope.Error != nil {
		return nil, fmt.Errorf("kvm guest agent: %s: %s", envelope.Error.Class, envelope.Error.Desc)
	}
	// Void commands (guest-file-close) may legitimately return no `return`
	// value; callers that need a payload unmarshal it and fail loudly there.
	return envelope.Return, nil
}

// kvmGuestExecStatus is the subset of GuestExecStatus we need.
type kvmGuestExecStatus struct {
	Exited       bool   `json:"exited"`
	ExitCode     *int   `json:"exitcode"`
	Signal       *int   `json:"signal"`
	OutData      string `json:"out-data"`
	ErrData      string `json:"err-data"`
	OutTruncated bool   `json:"out-truncated"`
	ErrTruncated bool   `json:"err-truncated"`
}

// execGuestAgent starts a guest-exec, polls guest-exec-status until the
// process exits, and exposes the captured streams through ExecSession. The
// guest agent has no streaming stdin, so Stdin fails closed; callers that
// need to push bytes (File Manager uploads) use GuestFileAccess instead.
func (d *kvm) execGuestAgent(ctx context.Context, name string, command []string) (*ExecSession, error) {
	if len(command) == 0 {
		command = []string{"/bin/sh"}
	}
	raw, err := d.guestAgent(ctx, name, guestAgentCommandTimeout, map[string]any{
		"execute": "guest-exec",
		"arguments": map[string]any{
			"path":           command[0],
			"arg":            command[1:],
			"capture-output": true,
		},
	})
	if err != nil {
		return nil, err
	}
	var started struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal(raw, &started); err != nil {
		return nil, fmt.Errorf("kvm guest agent guest-exec: %w", err)
	}
	if started.PID <= 0 {
		return nil, fmt.Errorf("kvm guest agent guest-exec returned an invalid pid")
	}

	runCtx, cancel := context.WithCancel(ctx)
	stdoutR, stdoutW := io.Pipe()
	stderrR, stderrW := io.Pipe()
	exitCh := make(chan struct{})
	var (
		exitCode int
		waitErr  error
	)
	go func() {
		fail := func(err error) {
			waitErr = err
			close(exitCh)
			_ = stdoutW.Close()
			_ = stderrW.Close()
		}
		for {
			select {
			case <-runCtx.Done():
				fail(runCtx.Err())
				return
			case <-time.After(guestAgentPollInterval):
			}
			raw, err := d.guestAgent(runCtx, name, 10*time.Second, map[string]any{
				"execute":   "guest-exec-status",
				"arguments": map[string]any{"pid": started.PID},
			})
			if err != nil {
				fail(err)
				return
			}
			var st kvmGuestExecStatus
			if err := json.Unmarshal(raw, &st); err != nil {
				fail(fmt.Errorf("kvm guest agent guest-exec-status: %w", err))
				return
			}
			if !st.Exited {
				continue
			}
			if st.OutTruncated || st.ErrTruncated {
				waitErr = fmt.Errorf("kvm guest agent truncated command output")
			}
			switch {
			case st.ExitCode != nil:
				exitCode = *st.ExitCode
			case st.Signal != nil:
				exitCode = 128 + *st.Signal
			default:
				exitCode = -1
			}
			// Signal Wait before draining so a caller that never reads the
			// pipes cannot deadlock it. Each stream is written and closed by
			// its own goroutine: a caller that only drains stdout must not be
			// blocked behind a stderr write (and vice versa).
			close(exitCh)
			go func() {
				writeGuestB64(stdoutW, st.OutData)
				_ = stdoutW.Close()
			}()
			go func() {
				writeGuestB64(stderrW, st.ErrData)
				_ = stderrW.Close()
			}()
			return
		}
	}()

	return &ExecSession{
		Stdin:  kvmNoStdin{},
		Stdout: stdoutR,
		Stderr: stderrR,
		Resize: func(int, int) error { return nil },
		Wait: func() (int, error) {
			<-exitCh
			return exitCode, waitErr
		},
		Close: func() error {
			cancel()
			_ = stdoutR.Close()
			_ = stderrR.Close()
			return nil
		},
	}, nil
}

// kvmNoStdin makes the guest-agent limitation explicit rather than silently
// dropping bytes a caller thinks it sent.
type kvmNoStdin struct{}

func (kvmNoStdin) Write([]byte) (int, error) {
	return 0, fmt.Errorf("kvm guest agent exec does not support stdin")
}
func (kvmNoStdin) Close() error { return nil }

func writeGuestB64(w io.Writer, s string) {
	if s == "" {
		return
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return
	}
	_, _ = w.Write(b)
}

// OpenGuestRead opens a guest file for chunked reads through the guest agent.
// The File Manager uses this instead of piping `cat` through Exec so files
// larger than the agent's single-command capture limit still stream fully.
func (d *kvm) OpenGuestRead(ctx context.Context, name, path string) (io.ReadCloser, error) {
	raw, err := d.guestAgent(ctx, name, guestAgentCommandTimeout, map[string]any{
		"execute":   "guest-file-open",
		"arguments": map[string]any{"path": path, "mode": "r"},
	})
	if err != nil {
		return nil, err
	}
	var handle int
	if err := json.Unmarshal(raw, &handle); err != nil {
		return nil, fmt.Errorf("kvm guest agent guest-file-open: %w", err)
	}
	return &kvmGuestFileReader{drv: d, name: name, ctx: ctx, handle: handle}, nil
}

// OpenGuestWrite opens (truncating) a guest file for chunked writes.
func (d *kvm) OpenGuestWrite(ctx context.Context, name, path string) (io.WriteCloser, error) {
	raw, err := d.guestAgent(ctx, name, guestAgentCommandTimeout, map[string]any{
		"execute":   "guest-file-open",
		"arguments": map[string]any{"path": path, "mode": "w"},
	})
	if err != nil {
		return nil, err
	}
	var handle int
	if err := json.Unmarshal(raw, &handle); err != nil {
		return nil, fmt.Errorf("kvm guest agent guest-file-open: %w", err)
	}
	return &kvmGuestFileWriter{drv: d, name: name, ctx: ctx, handle: handle}, nil
}

type kvmGuestFileReader struct {
	drv    *kvm
	name   string
	ctx    context.Context
	handle int
	buf    []byte
	eof    bool
	closed bool
}

func (r *kvmGuestFileReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if len(r.buf) > 0 {
			n := copy(p, r.buf)
			r.buf = r.buf[n:]
			return n, nil
		}
		if r.eof {
			return 0, io.EOF
		}
		raw, err := r.drv.guestAgent(r.ctx, r.name, guestAgentCommandTimeout, map[string]any{
			"execute":   "guest-file-read",
			"arguments": map[string]any{"handle": r.handle, "count": guestAgentFileChunk},
		})
		if err != nil {
			return 0, err
		}
		var res struct {
			Count  int    `json:"count"`
			BufB64 string `json:"buf-b64"`
			EOF    bool   `json:"eof"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return 0, fmt.Errorf("kvm guest agent guest-file-read: %w", err)
		}
		r.eof = res.EOF
		if res.BufB64 == "" {
			if r.eof {
				return 0, io.EOF
			}
			return 0, io.ErrUnexpectedEOF
		}
		data, err := base64.StdEncoding.DecodeString(res.BufB64)
		if err != nil {
			return 0, fmt.Errorf("kvm guest agent guest-file-read: %w", err)
		}
		if res.Count > 0 && int(res.Count) < len(data) {
			data = data[:res.Count]
		}
		r.buf = data
	}
}

func (r *kvmGuestFileReader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := r.drv.guestAgent(ctx, r.name, 10*time.Second, map[string]any{
		"execute":   "guest-file-close",
		"arguments": map[string]any{"handle": r.handle},
	})
	return err
}

type kvmGuestFileWriter struct {
	drv    *kvm
	name   string
	ctx    context.Context
	handle int
	closed bool
}

func (w *kvmGuestFileWriter) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		n := len(p)
		if n > guestAgentFileChunk {
			n = guestAgentFileChunk
		}
		raw, err := w.drv.guestAgent(w.ctx, w.name, guestAgentCommandTimeout, map[string]any{
			"execute": "guest-file-write",
			"arguments": map[string]any{
				"handle":  w.handle,
				"buf-b64": base64.StdEncoding.EncodeToString(p[:n]),
			},
		})
		if err != nil {
			return total, err
		}
		var res struct {
			Count int `json:"count"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return total, fmt.Errorf("kvm guest agent guest-file-write: %w", err)
		}
		if res.Count <= 0 {
			return total, io.ErrShortWrite
		}
		total += res.Count
		p = p[res.Count:]
	}
	return total, nil
}

func (w *kvmGuestFileWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := w.drv.guestAgent(ctx, w.name, 10*time.Second, map[string]any{
		"execute":   "guest-file-close",
		"arguments": map[string]any{"handle": w.handle},
	})
	return err
}

// Runner prefers the QEMU guest agent: /proc inside the VM gives real CPU,
// memory, process and listening-socket data through the same non-TTY Exec
// path automation uses. When the agent is absent it falls back to libvirt's
// host-side counters, leaving processes/ports empty (the panel renders "no
// data" for them).
func (d *kvm) UpdatePorts(ctx context.Context, name string, allocs []PortAllocation) (string, error) {
	return "", nil
}

func (d *kvm) Runner(ctx context.Context, name string) (metrics, processes, ports, info string, err error) {
	if err := binMissing("virsh"); err != nil {
		return "{}", "[]", "[]", "{}", err
	}

	// Prefer the QEMU guest agent: /proc inside the VM gives real CPU,
	// memory, process and listening-socket data. Fall back to libvirt's
	// host-side counters when the agent is not installed or connected.
	if m, p, po, i, gerr := gatherViaShell(ctx, name, d, "instance"); gerr == nil && normalizeJSON(m) != "" {
		return m, p, po, i, nil
	}

	var memUsed, memTotal int64
	if out, err := asExec(ctx, "", "virsh", "dommemstat", "--domain", name); err == nil {
		for _, line := range strings.Split(out, "\n") {
			fs := strings.Fields(line)
			if len(fs) != 2 {
				continue
			}
			v := parseInt(fs[1]) * 1024
			switch fs[0] {
			case "rss":
				memUsed = v
			case "actual":
				memTotal = v
			}
		}
	}
	if memTotal == 0 && memUsed > 0 {
		memTotal = memUsed
	}

	var cpuTime int64
	if out, err := asExec(ctx, "", "virsh", "cpu-stats", "--domain", name); err == nil {
		for _, line := range strings.SplitN(out, "\n", -1) {
			if strings.Contains(line, "Total") {
				fs := strings.Fields(line)
				for _, f := range fs {
					if n := parseInt(f); n > 0 {
						cpuTime = n
						break
					}
				}
			}
		}
	}

	type kvmIface struct {
		name string
		rx   int64
		tx   int64
	}
	ifaces := map[int]*kvmIface{}
	netOK := false
	if out, err := asExec(ctx, "", "virsh", "domstats", "--domain", name, "--interface", "--balloon"); err == nil {
		netOK = true
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "net.") {
				continue
			}
			fs := strings.SplitN(line, "=", 2)
			if len(fs) != 2 {
				continue
			}
			key := strings.Split(fs[0], ".")
			if len(key) < 3 {
				continue
			}
			idx, ierr := strconv.Atoi(key[1])
			if ierr != nil {
				continue
			}
			stat := ifaces[idx]
			if stat == nil {
				stat = &kvmIface{}
				ifaces[idx] = stat
			}
			val := parseInt(strings.TrimSpace(fs[1]))
			switch {
			case key[2] == "name":
				stat.name = strings.TrimSpace(fs[1])
			case key[2] == "rx" && len(key) >= 4 && key[3] == "bytes":
				stat.rx = val
			case key[2] == "tx" && len(key) >= 4 && key[3] == "bytes":
				stat.tx = val
			}
		}
	}

	status := ""
	if out, err := asExec(ctx, "", "virsh", "domstate", "--domain", name); err == nil {
		status = strings.TrimSpace(out)
	}

	info = fmt.Sprintf(`{"status":%q,"cpu_time_ns":%d}`, status, cpuTime)
	unsupported := []string{"cpu_pct", "disk_used", "disk_total", "load1", "uptime"}
	payload := map[string]any{
		"status":        status,
		"metrics_scope": "instance",
		"net_scope":     "instance",
	}
	if memTotal > 0 {
		payload["mem_used"] = memUsed
		payload["mem_total"] = memTotal
		payload["mem"] = memUsed
	} else {
		unsupported = append(unsupported, "mem_used", "mem_total")
	}
	if netOK {
		names := make([]int, 0, len(ifaces))
		for idx := range ifaces {
			names = append(names, idx)
		}
		sort.Ints(names)
		list := make([]map[string]any, 0, len(names))
		var netIn, netOut int64
		for _, idx := range names {
			stat := ifaces[idx]
			if stat == nil {
				continue
			}
			name := stat.name
			if name == "" {
				name = fmt.Sprintf("net%d", idx)
			}
			netIn += stat.rx
			netOut += stat.tx
			list = append(list, map[string]any{
				"name": name, "rx": stat.rx, "tx": stat.tx, "virtual": false,
			})
		}
		payload["net_in"] = netIn
		payload["net_out"] = netOut
		payload["net_interfaces"] = list
	} else {
		unsupported = append(unsupported, "net_in", "net_out")
	}
	payload["unsupported"] = unsupported
	if b, merr := json.Marshal(payload); merr == nil {
		metrics = string(b)
	} else {
		metrics = fmt.Sprintf(`{"status":%q,"metrics_scope":"instance","net_scope":"instance","unsupported":["cpu_pct","disk_used","disk_total","load1","uptime"]}`, status)
	}
	return metrics, "[]", "[]", info, nil
}

// Snapshot creates, restores, or deletes a snapshot of the instance.
// For KVM, we use `virsh snapshot-create` to create a snapshot of a domain.
// Action is one of "create", "restore", "delete".
func (d *kvm) Snapshot(ctx context.Context, name string, action string, snapName string, snapType string, location string) (string, int64, error) {
	if err := binMissing("virsh"); err != nil {
		return "", 0, err
	}

	switch action {
	case "create":
		// Create a snapshot of the domain
		if snapName == "" {
			return "", 0, fmt.Errorf("snapshot name is required for create action")
		}

		// Create the snapshot
		out, err := asExec(ctx, "", "virsh", "snapshot-create-as", "--domain", name, "--name", snapName, "--disk-only", "--atomic")
		if err != nil {
			return "", 0, fmt.Errorf("virsh snapshot-create failed: %w", err)
		}

		// The output contains the snapshot name
		snapshotName := strings.TrimSpace(out)
		if snapshotName == "" {
			return "", 0, fmt.Errorf("virsh snapshot-create returned empty snapshot name")
		}

		// If requested, export the snapshot to a tar file
		if snapType == "tar" && location != "" {
			return "", 0, fmt.Errorf("tar export not implemented for KVM snapshots")
		}

		return snapshotName, 0, nil

	case "restore":
		// Restore from a snapshot
		if snapName == "" {
			return "", 0, fmt.Errorf("snapshot name is required for restore action")
		}

		// Restore the snapshot
		_, err := asExec(ctx, "", "virsh", "snapshot-revert", "--domain", name, "--snapshotname", snapName, "--running")
		if err != nil {
			return "", 0, fmt.Errorf("virsh snapshot-revert failed: %w", err)
		}

		return "", 0, nil

	case "delete":
		// Delete the snapshot
		if snapName == "" {
			return "", 0, fmt.Errorf("snapshot name is required for delete action")
		}

		_, err := asExec(ctx, "", "virsh", "snapshot-delete", "--domain", name, "--snapshotname", snapName)
		if err != nil {
			return "", 0, fmt.Errorf("virsh snapshot-delete failed: %w", err)
		}

		return "", 0, nil

	default:
		return "", 0, fmt.Errorf("invalid snapshot action: %s", action)
	}
}
