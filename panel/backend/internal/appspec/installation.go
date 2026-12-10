package appspec

import (
	"fmt"
	"strings"
	"time"
)

// Installation lifecycle states. The database status reflects the actual
// workload/process state as reported by the edge, not merely the last API
// request; the state machine below is enforced on every write.
const (
	InstallPending      = "pending"
	InstallInstalling   = "installing"
	InstallStopped      = "stopped"
	InstallStarting     = "starting"
	InstallRunning      = "running"
	InstallStopping     = "stopping"
	InstallUpdating     = "updating"
	InstallFailed       = "failed"
	InstallError        = "error"
	InstallUninstalling = "uninstalling"
	InstallDeleted      = "deleted"
)

// InstallationStatuses is the canonical ordered state list.
var InstallationStatuses = []string{
	InstallPending, InstallInstalling, InstallStopped, InstallStarting,
	InstallRunning, InstallStopping, InstallUpdating, InstallFailed,
	InstallError, InstallUninstalling, InstallDeleted,
}

// installationTransitions is the allow-list of lifecycle moves. Repeating the
// same state is permitted (idempotent reconciliation) except for terminal
// deleted.
var installationTransitions = map[string]map[string]bool{
	InstallPending:    {InstallInstalling: true, InstallStopped: true, InstallFailed: true, InstallDeleted: true},
	InstallInstalling: {InstallStarting: true, InstallRunning: true, InstallStopped: true, InstallFailed: true, InstallError: true, InstallUninstalling: true, InstallDeleted: true},
	InstallStopped:    {InstallStarting: true, InstallRunning: true, InstallUpdating: true, InstallUninstalling: true, InstallFailed: true, InstallError: true, InstallDeleted: true},
	InstallStarting:   {InstallRunning: true, InstallStopped: true, InstallFailed: true, InstallError: true, InstallStopping: true, InstallUninstalling: true, InstallDeleted: true},
	InstallRunning:    {InstallStopping: true, InstallStopped: true, InstallUpdating: true, InstallStarting: true, InstallFailed: true, InstallError: true, InstallUninstalling: true, InstallDeleted: true},
	InstallStopping:   {InstallStopped: true, InstallStarting: true, InstallRunning: true, InstallFailed: true, InstallError: true, InstallUninstalling: true, InstallDeleted: true},
	InstallUpdating:   {InstallStarting: true, InstallRunning: true, InstallStopped: true, InstallFailed: true, InstallError: true, InstallUninstalling: true, InstallDeleted: true},
	InstallFailed:     {InstallStarting: true, InstallStopped: true, InstallUpdating: true, InstallUninstalling: true, InstallError: true, InstallDeleted: true},
	InstallError:      {InstallStarting: true, InstallStopped: true, InstallUpdating: true, InstallUninstalling: true, InstallFailed: true, InstallDeleted: true},
	InstallUninstalling: {InstallDeleted: true, InstallStopped: true, InstallFailed: true, InstallError: true},
	InstallDeleted:      {},
}

// ValidInstallationStatus reports whether s is a known state.
func ValidInstallationStatus(s string) bool {
	for _, v := range InstallationStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// CanTransitionInstallation enforces the installation state machine
// (fail closed on unknown states, allow idempotent same-state writes).
func CanTransitionInstallation(from, to string) error {
	if !ValidInstallationStatus(from) {
		return fmt.Errorf("unknown current installation status %q", from)
	}
	if !ValidInstallationStatus(to) {
		return fmt.Errorf("unknown target installation status %q", to)
	}
	if from == to {
		if from == InstallDeleted {
			return fmt.Errorf("installation is permanently deleted")
		}
		return nil
	}
	if installationTransitions[from][to] {
		return nil
	}
	return fmt.Errorf("invalid installation state transition %s → %s", from, to)
}

// InstallationResourceLimits are the optional host-process bounds applied by
// the edge supervisor (best effort, POSIX ulimit). Zero = unlimited.
type InstallationResourceLimits struct {
	MemoryMB int64 `json:"memory_mb,omitempty"`
	PIDs     int64 `json:"pids,omitempty"`
	// CPUShares is recorded for scheduling/display. Host-mode enforcement
	// uses nice rather than cgroups; container modes enforce real quotas at
	// the workload layer.
	CPUShares int64 `json:"cpu_shares,omitempty"`
}

// ValidateResourceLimits bounds the values accepted from clients.
func ValidateResourceLimits(l InstallationResourceLimits) error {
	if l.MemoryMB < 0 || l.MemoryMB > 1<<20 {
		return fmt.Errorf("memory_mb must be between 0 and 1048576")
	}
	if l.PIDs < 0 || l.PIDs > 1<<16 {
		return fmt.Errorf("pids must be between 0 and 65536")
	}
	if l.CPUShares < 0 || l.CPUShares > 1024 {
		return fmt.Errorf("cpu_shares must be between 0 and 1024")
	}
	return nil
}

// Schedule overlap policies.
const (
	OverlapSkip  = "skip"
	OverlapQueue = "queue"
	OverlapAllow = "allow"
)

// Missed-run policies when the panel was down at the scheduled instant.
const (
	MissedSkip    = "skip"
	MissedRunOnce = "run_once"
)

// NormalizeOverlap validates a schedule overlap policy.
func NormalizeOverlap(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", OverlapSkip:
		return OverlapSkip, nil
	case OverlapQueue:
		return OverlapQueue, nil
	case OverlapAllow:
		return OverlapAllow, nil
	}
	return "", fmt.Errorf("overlap_policy must be skip, queue or allow")
}

// NormalizeMissed validates a missed-execution policy.
func NormalizeMissed(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", MissedSkip:
		return MissedSkip, nil
	case MissedRunOnce:
		return MissedRunOnce, nil
	}
	return "", fmt.Errorf("missed_policy must be skip or run_once")
}

// ScheduleKindCron / ScheduleKindOnce.
const (
	ScheduleKindCron = "cron"
	ScheduleKindOnce = "once"
)

// NormalizeScheduleKind validates the schedule kind.
func NormalizeScheduleKind(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ScheduleKindCron:
		return ScheduleKindCron, nil
	case ScheduleKindOnce:
		return ScheduleKindOnce, nil
	}
	return "", fmt.Errorf("kind must be cron or once")
}

// LoadLocation validates a timezone name (IANA). Empty means UTC.
func LoadLocation(name string) (*time.Location, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q", name)
	}
	return loc, nil
}
