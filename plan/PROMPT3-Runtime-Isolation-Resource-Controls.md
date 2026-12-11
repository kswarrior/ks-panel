# PROMPT 3 — Runtime Isolation and Resource Controls

Target: 14/15

Perform a deep audit of every KS Panel runtime driver:

- Docker
- LXD
- KVM/libvirt
- Multipass
- Host

The objective is to make runtime isolation and resource enforcement reliable and explicit.

Focus on:

1. CPU limits and enforcement.
2. Memory limits and enforcement.
3. Storage quotas.
4. Network isolation.
5. Process isolation.
6. Runtime lifecycle operations.
7. Resource accounting.
8. Container and VM cleanup.
9. Startup and shutdown reliability.
10. Failure recovery.

Create a consistent runtime-driver capability model.

Every driver must explicitly declare which features it truly supports.

Requirements:

- Never report an unsupported resource limit as successfully enforced.
- Never claim that Host mode provides container-level isolation.
- Make Host mode explicitly trusted-only, with strong administrative warnings and appropriate restrictions.
- Ensure Docker containers use safe isolation settings.
- Verify LXD isolation and resource restrictions.
- Verify KVM/libvirt VM resource enforcement.
- Verify Multipass behavior rather than assuming it behaves identically to other drivers.
- Prevent one server from accessing another server's resources.
- Prevent resource cleanup from deleting unrelated workloads.
- Handle failed provisioning and partial cleanup safely.

Where a runtime cannot provide a security guarantee, expose that limitation honestly.

Add driver-specific tests and a consistent set of runtime integration tests.

Do not remove existing drivers to simplify implementation.

---

## Progress Tracking

### Phase 1: Audit Current State ✅
- [x] Read and analyze all 5 driver implementations
- [x] Document current resource enforcement per driver
- [x] Identify gaps and inconsistencies

### Phase 2: Define Capability Model ✅
- [x] Create `DriverCapabilities` struct
- [x] Add `Capabilities()` method to Driver interface
- [x] Implement for each driver

### Phase 3: Fix Resource Enforcement Gaps
- [ ] Docker: Verify CPU/memory/storage limits work correctly
- [ ] LXD: Verify config limits enforcement
- [ ] KVM: Verify libvirt resource controls
- [ ] Multipass: Verify resource limits
- [ ] Host: Mark as NO isolation, add warnings

### Phase 4: Runtime Lifecycle Reliability
- [ ] Handle failed deployments with cleanup
- [ ] Idempotent stop/kill/destroy
- [ ] Partial failure recovery

### Phase 5: Cross-Instance Isolation
- [ ] Prevent resource access between instances
- [ ] Secure cleanup (no collateral damage)

### Phase 6: Panel Integration ✅
- [x] Add capability endpoint to edge API (`/api/edge/drivers`)
- [ ] Add validation in panel backend to reject unsupported limits
- [ ] Add Host mode warnings in template/instance creation

### Phase 7: Tests
- [ ] Driver-specific unit tests
- [ ] Integration tests for capability model

---

## Audit Summary (Current State)

### Docker Driver (`docker.go`)
**Resource Limits Supported:**
- CPU: `--cpus`, `--cpu-shares`, `--cpu-quota`, `--cpuset-cpus`, `--cpuset-mems` ✅
- Memory: `--memory`, `--memory-swap`, `--memory-reservation`, `--memory-swappiness`, `--kernel-memory`, `--oom-score-adj` ✅
- PIDs: `--pids-limit` ✅
- Block I/O: `--blkio-weight` ✅
- Shared Memory: `--shm-size` ✅
- **Disk: NOT SUPPORTED** (explicitly dropped - no portable docker run flag) ⚠️

**Isolation:**
- Process: Container namespace isolation ✅
- Network: Bridge/host/overlay networks ✅
- Filesystem: OverlayFS with copy-on-write ✅

**Lifecycle:**
- Deploy: Creates container with `-i -d` flags, pulls image if needed ✅
- Start/Stop/Kill: Idempotent, clears restart policy ✅
- Destroy: `rm -f` with already-gone handling ✅
- Status: Inspects container state ✅

**Metrics:**
- Overrides `mem_total` from `--memory` limit ✅
- Overrides `disk_used` from SizeRw + bind mounts ✅
- Overrides `uptime` from container StartedAt ✅

**Gaps:**
- No disk quota enforcement (by design - requires host-level docker storage config)
- No network isolation verification
- No explicit capability declaration

---

### LXD Driver (`lxd.go`)
**Resource Limits Supported:**
- CPU: `limits.cpu` via `-c` config ✅
- Memory: `limits.memory` via `-c` config ✅
- Disk: `limits.disk` / storage volume size (via profile/config) ⚠️
- **Network: No live port reconciliation** (UpdatePorts no-op) ⚠️

**Isolation:**
- Process: LXD container namespaces ✅
- Network: LXD managed bridges ✅
- Filesystem: ZFS/btrfs/dir storage pools ✅

**Lifecycle:**
- Deploy: `lxc launch` with profiles and config ✅
- Start/Stop/Kill: Idempotent with error handling ✅
- Destroy: `lxc delete --force` ✅
- Status: `lxc info` parsing ✅

**Metrics:**
- Overrides `mem_total` from `limits.memory` ✅
- Overrides `uptime` from LXD Started timestamp ✅

**Gaps:**
- Disk quota enforcement unclear (depends on storage pool)
- No CPU/memory enforcement verification in Runner
- No explicit capability declaration

---

### KVM Driver (`kvm.go`)
**Resource Limits Supported:**
- CPU: `--vcpus` (virt-install) ✅
- Memory: `--ram` (virt-install, MB) ✅
- Disk: `--disk size=N` (GB) ✅
- **Network: No live port reconciliation** (UpdatePorts no-op) ⚠️

**Isolation:**
- Process: Full VM isolation (hardware virtualization) ✅
- Network: Libvirt networks (bridge/macvtap) ✅
- Filesystem: Separate disk images (qcow2/raw) ✅

**Lifecycle:**
- Deploy: `virt-install --import --noreboot` then `virsh start` ✅
- Start/Stop/Kill: `virsh start/shutdown/destroy` ✅
- Destroy: `virsh destroy` + `undefine --remove-all-storage` ✅
- Status: `virsh domstate` ✅

**Metrics:**
- Guest agent preferred (real /proc inside VM) ✅
- Falls back to libvirt host-side counters ✅
- Explicitly marks unsupported fields (cpu_pct, disk_used, disk_total, load1, uptime) ✅

**Gaps:**
- No CPU/memory limit verification after deploy
- Guest agent required for accurate metrics
- No explicit capability declaration

---

### Multipass Driver (`multipass.go`)
**Resource Limits Supported:**
- CPU: `--cpus` ✅
- Memory: `--memory` ✅
- Disk: `--disk` ✅
- **Network: No live port reconciliation** (UpdatePorts no-op) ⚠️

**Isolation:**
- Process: Full VM isolation (multipass/Ubuntu VMs) ✅
- Network: Multipass managed bridges ✅
- Filesystem: Separate disk images ✅

**Lifecycle:**
- Deploy: `multipass launch` with resources ✅
- Start/Stop: `multipass start/stop` ✅
- Kill: Maps to Stop (no force-stop flag) ⚠️
- Destroy: `multipass delete --purge` ✅
- Status: `multipass info --format json` ✅

**Metrics:**
- Uses gatherViaShell (real /proc inside VM) ✅
- No mem_total override needed (VM kernel reports correct RAM) ✅

**Gaps:**
- Kill = Stop (no SIGKILL equivalent) ⚠️
- No snapshot tar export ⚠️
- No explicit capability declaration

---

### Host Driver (`host.go`)
**Resource Limits Supported:**
- **NONE** - runs directly on host filesystem ⚠️

**Isolation:**
- **Process: NO isolation** (same PID namespace as host) ⚠️
- **Network: NO isolation** (binds host ports directly) ⚠️
- **Filesystem: NO isolation** (host directory) ⚠️

**Lifecycle:**
- Deploy: Creates dir, writes config/run.sh, starts process ✅
- Start/Stop/Kill: PID-based with SIGTERM/SIGKILL ✅
- Destroy: Removes entire instance directory ✅
- Status: PID file + kill -0 probe ✅

**Metrics:**
- Uses gatherViaShell with scope="host" ✅
- Explicitly marks ALL metrics as unsupported ✅
- Reports host-wide numbers honestly ✅

**Gaps:**
- **No warning about lack of isolation** ⚠️
- **No trusted-only restriction** ⚠️
- No resource enforcement whatsoever ⚠️
- No explicit capability declaration

---

## Capability Model Design

```go
// DriverCapabilities declares what a driver truly supports.
// Used by the panel to show honest capabilities and prevent
// misconfiguration (e.g., requesting disk quota on docker).
type DriverCapabilities struct {
	// Resource Limits
	CPULimit        bool // Can enforce CPU quota/shares
	MemoryLimit     bool // Can enforce memory limit
	DiskLimit       bool // Can enforce disk/storage quota
	PIDsLimit       bool // Can enforce process limit
	
	// Network
	PortMapping     bool // Can map host:container ports
	NetworkIsolation bool // Provides network namespace/bridge isolation
	
	// Isolation
	ProcessIsolation  bool // Separate PID namespace
	FilesystemIsolation bool // Separate filesystem view
	
	// Lifecycle
	SnapshotCreate  bool
	SnapshotRestore bool
	SnapshotDelete  bool
	SnapshotExport  bool // Can export to tar
	
	// Trust Level
	TrustedOnly     bool // Host mode: requires explicit admin trust
	
	// Notes for UI
	Limitations     []string // Human-readable limitations
}
```

---

## Implementation Plan

1. **Add `Capabilities() DriverCapabilities` to Driver interface** (`drivers.go`)
2. **Implement for each driver** with honest capabilities
3. **Update panel backend** to fetch and display capabilities
4. **Add validation** in panel to reject unsupported limits
5. **Add Host mode warnings** in template/instance creation
6. **Add tests** for capability model and resource enforcement