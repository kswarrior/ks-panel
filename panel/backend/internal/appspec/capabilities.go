package appspec

import (
	"fmt"
	"sort"
	"strings"
)

// Access-level ranking per capability. Higher ranks are strictly stronger.
var capabilityLevels = map[string]map[string]int{
	CapNetwork: {
		LevelConnect: 1,
		LevelListen:  2,
	},
	CapFilesystem: {
		LevelReadOnly:  1,
		LevelReadWrite: 2,
	},
	CapOutboundHTTP: {
		LevelStandard:     1,
		LevelUnrestricted: 2,
	},
	CapProcessControl: {
		LevelSpawn: 1,
		LevelFull:  2,
	},
}

// Canonical capability keys (match panel/frontend/src/features/applications/types).
const (
	CapNetwork        = "network"
	CapFilesystem     = "filesystem"
	CapOutboundHTTP   = "outbound_http"
	CapProcessControl = "process_control"
)

// Canonical access levels.
const (
	LevelListen       = "listen"
	LevelConnect      = "connect"
	LevelReadOnly     = "read_only"
	LevelReadWrite    = "read_write"
	LevelStandard     = "standard"
	LevelUnrestricted = "unrestricted"
	LevelSpawn        = "spawn"
	LevelFull         = "full"
)

// Capability describes one capability the panel understands and can enforce
// (or explicitly refuses). Enforcement is per execution mode:
//
//   - container/VM modes (docker, lxd, kvm, multipass) are an OS boundary:
//     the workload's own filesystem/network/process isolation contains the
//     script, so the granted capability does not widen host access.
//   - host mode has NO sandbox. Requesting any capability on host mode is
//     refused unless the caller holds the trusted-host permission; host mode
//     without capabilities still requires the application-admin gate.
type Capability struct {
	Key         string
	Label       string
	Description string
	Levels      []string
	// Requires lists capabilities that must also be requested (key must be
	// present and its level at least the required rank).
	Requires map[string]string
	// Conflicts lists capability keys that cannot be combined with this one.
	Conflicts []string
	// HostEnforceable is false for every capability: the host has no sandbox.
	HostEnforceable bool
}

// CapabilityRegistry is the immutable registry validated on every write.
var CapabilityRegistry = map[string]Capability{
	CapNetwork: {
		Key:             CapNetwork,
		Label:           "Network access",
		Description:     "Open listening ports or make outbound connections.",
		Levels:          []string{LevelConnect, LevelListen},
		HostEnforceable: false,
	},
	CapFilesystem: {
		Key:             CapFilesystem,
		Label:           "File storage",
		Description:     "Read or write files on the execution target.",
		Levels:          []string{LevelReadOnly, LevelReadWrite},
		HostEnforceable: false,
	},
	CapOutboundHTTP: {
		Key:             CapOutboundHTTP,
		Label:           "Outbound HTTP",
		Description:     "Make HTTP(S) requests to external APIs.",
		Levels:          []string{LevelStandard, LevelUnrestricted},
		Requires:        map[string]string{CapNetwork: LevelConnect},
		HostEnforceable: false,
	},
	CapProcessControl: {
		Key:             CapProcessControl,
		Label:           "Process control",
		Description:     "Spawn and control child processes.",
		Levels:          []string{LevelSpawn, LevelFull},
		HostEnforceable: false,
	},
}

// CapabilityKeys returns the registry keys sorted for stable UI/error output.
func CapabilityKeys() []string {
	keys := make([]string, 0, len(CapabilityRegistry))
	for k := range CapabilityRegistry {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ValidateCapability rejects unknown capability names and levels. The check is
// deliberately strict (fail closed): an unknown string is never stored.
func ValidateCapability(key, level string) error {
	def, ok := CapabilityRegistry[key]
	if !ok {
		return fmt.Errorf("unknown capability %q (allowed: %s)", key, strings.Join(CapabilityKeys(), ", "))
	}
	if level == "" {
		return fmt.Errorf("capability %q needs an access_level (allowed: %s)", key, strings.Join(def.Levels, ", "))
	}
	for _, l := range def.Levels {
		if level == l {
			return nil
		}
	}
	return fmt.Errorf("capability %q: unsupported access_level %q (allowed: %s)", key, level, strings.Join(def.Levels, ", "))
}

// ValidateCapabilityDependencies enforces Requires/Conflicts across the
// requested set. The caller must already have validated each entry.
func ValidateCapabilityDependencies(reqs []PermissionReq) error {
	byKey := make(map[string]string, len(reqs))
	for _, r := range reqs {
		byKey[r.Capability] = r.AccessLevel
	}
	for _, r := range reqs {
		def := CapabilityRegistry[r.Capability]
		for depKey, depLevel := range def.Requires {
			got, ok := byKey[depKey]
			if !ok {
				return fmt.Errorf("capability %q requires %q", r.Capability, depKey)
			}
			if capabilityLevels[depKey][got] < capabilityLevels[depKey][depLevel] {
				return fmt.Errorf("capability %q requires %s level %q or stronger", r.Capability, depKey, depLevel)
			}
		}
		for _, conflict := range def.Conflicts {
			if _, ok := byKey[conflict]; ok {
				return fmt.Errorf("capability %q conflicts with %q", r.Capability, conflict)
			}
		}
	}
	return nil
}

// Execution modes supported by runs/installations.
const (
	ModeHost      = "host"
	ModeDocker    = "docker"
	ModeLXD       = "lxd"
	ModeKVM       = "kvm"
	ModeMultipass = "multipass"
)

// ExecModes is the canonical ordered execution-mode list.
var ExecModes = []string{ModeHost, ModeDocker, ModeLXD, ModeKVM, ModeMultipass}

// NormalizeExecMode validates an execution mode.
func NormalizeExecMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return ModeHost, nil
	}
	for _, m := range ExecModes {
		if mode == m {
			return mode, nil
		}
	}
	return "", fmt.Errorf("exec_mode must be host, docker, lxd, kvm or multipass")
}

// IsSandboxedMode reports whether the mode is a container/VM boundary
// (docker/lxd/kvm/multipass) rather than direct host execution.
func IsSandboxedMode(mode string) bool {
	switch mode {
	case ModeDocker, ModeLXD, ModeKVM, ModeMultipass:
		return true
	}
	return false
}

// CapabilityEnforcementError explains whether the granted capabilities can be
// enforced for a mode. Host mode cannot enforce any capability, so callers
// must require the administrator trusted-host gate (see handlers). A nil
// error for host mode means "there are no requested capabilities"; the
// execution is still gated as arbitrary code.
func CapabilityEnforcementError(mode string, granted []PermissionReq) error {
	if IsSandboxedMode(mode) {
		return nil
	}
	if len(granted) > 0 {
		return fmt.Errorf("host execution cannot enforce capabilities (%s); use a container/VM workload or an administrator-approved trusted host policy",
			capabilitySummary(granted))
	}
	return nil
}

func capabilitySummary(reqs []PermissionReq) string {
	parts := make([]string, 0, len(reqs))
	for _, r := range reqs {
		parts = append(parts, r.Capability+"="+r.AccessLevel)
	}
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

// GrantedCapabilities filters the requested rows to the ones an admin has
// approved. The caller supplies canonical rows from application_permissions.
type CapabilityGrant struct {
	Capability  string
	AccessLevel string
	Granted     bool
}

// GrantedReqs returns the requested rows that are granted, validating names
// again (defence in depth for legacy rows with unknown capability strings).
func GrantedReqs(rows []CapabilityGrant) ([]PermissionReq, error) {
	out := make([]PermissionReq, 0, len(rows))
	for _, row := range rows {
		if !row.Granted {
			continue
		}
		if err := ValidateCapability(row.Capability, row.AccessLevel); err != nil {
			return nil, fmt.Errorf("granted permission is not enforceable: %w", err)
		}
		out = append(out, PermissionReq{Capability: row.Capability, AccessLevel: row.AccessLevel})
	}
	return out, nil
}
