package repository

import (
	"database/sql"
	"strings"
	"time"

	"github.com/example/kspanel/internal/db"
)

// Panel auto-update-check state (settings KV singleton, no migration needed).
// Stored as plain TEXT rows in the existing settings table so the state
// survives restarts on all three engines without a new migration.
//
// The panel always re-fetches version.json in the background every five
// minutes (handlers.PanelAutoCheckTick, driven by the launch ticker) — it is
// a cheap manifest read, so there is no operator-tuned interval for it.
//
// On top of that, the operator can switch AUTO UPDATE on (System → Panel →
// Update Channel). While it is on the panel re-checks the manifest every
// 25 seconds and installs a published update by itself — no confirmation
// dialog, no delay. The flag plus the "last auto-applied version" guard live
// here so the toggle survives a restart and a mismatched publish can never
// hot-loop the same version every 25 seconds.
const (
	PanelUpdateAutoLastCheckKey    = "panel_update_auto_last_check_at"
	PanelUpdateAutoLastRemoteKey   = "panel_update_auto_last_remote"
	PanelUpdateAutoLastAvailKey    = "panel_update_auto_last_available"
	PanelUpdateAutoLastErrorKey    = "panel_update_auto_last_error"
	PanelUpdateAutoLastLocalKey    = "panel_update_auto_last_local"
	PanelUpdateAutoEnabledKey      = "panel_update_auto_enabled"
	PanelUpdateAutoAppliedKey      = "panel_update_auto_applied_version"
	PanelUpdateAutoTimeLayout      = time.RFC3339
	DefaultPanelUpdateAutoInterval = 5 // minutes — always-on manifest recheck
	// DefaultPanelUpdateAutoApplyInterval is the re-check cadence while
	// AUTO UPDATE is enabled: 25 seconds.
	DefaultPanelUpdateAutoApplyInterval = 25 // seconds — auto-update recheck
)

// PanelUpdateAutoState is the persisted auto-check status.
type PanelUpdateAutoState struct {
	LastCheckAt   *time.Time
	LastRemote    string
	LastAvailable *bool
	LastError     string
	LastLocal     string
	// Enabled mirrors PanelUpdateAutoEnabledKey. Missing row = disabled
	// (fail-closed: the panel never self-updates unless an operator opted in).
	Enabled bool
	// AppliedVersion is the remote version the panel auto-installed last.
	// A repeat of the same version is skipped so a broken publish cannot
	// make the panel re-download the same binary every 25 seconds.
	AppliedVersion string
}

// GetPanelUpdateAutoState loads the persisted auto-check status. Never fails
// the caller on corrupt values — they degrade to "never checked" so the API
// renders defaults instead of 500ing.
func GetPanelUpdateAutoState(con *sql.DB, d db.Dialect) PanelUpdateAutoState {
	st := PanelUpdateAutoState{}
	if con == nil {
		return st
	}
	if v, err := settingsGet(con, d, PanelUpdateAutoLastCheckKey); err == nil && strings.TrimSpace(v) != "" {
		if t, perr := time.Parse(PanelUpdateAutoTimeLayout, strings.TrimSpace(v)); perr == nil {
			utc := t.UTC()
			st.LastCheckAt = &utc
		}
	}
	if v, err := settingsGet(con, d, PanelUpdateAutoLastRemoteKey); err == nil {
		st.LastRemote = strings.TrimSpace(v)
	}
	if v, err := settingsGet(con, d, PanelUpdateAutoLastAvailKey); err == nil && strings.TrimSpace(v) != "" {
		t := strings.TrimSpace(v)
		b := t == "1" || strings.EqualFold(t, "true")
		st.LastAvailable = &b
	}
	if v, err := settingsGet(con, d, PanelUpdateAutoLastErrorKey); err == nil {
		st.LastError = strings.TrimSpace(v)
	}
	if v, err := settingsGet(con, d, PanelUpdateAutoLastLocalKey); err == nil {
		st.LastLocal = strings.TrimSpace(v)
	}
	if v, err := settingsGet(con, d, PanelUpdateAutoEnabledKey); err == nil {
		t := strings.TrimSpace(v)
		st.Enabled = t == "1" || strings.EqualFold(t, "true")
	}
	if v, err := settingsGet(con, d, PanelUpdateAutoAppliedKey); err == nil {
		st.AppliedVersion = strings.TrimSpace(v)
	}
	return st
}

// GetPanelUpdateAutoEnabled reports whether AUTO UPDATE is switched on.
// A missing/corrupt row reads as disabled — the panel never self-updates
// unless an operator explicitly opted in.
func GetPanelUpdateAutoEnabled(con *sql.DB, d db.Dialect) bool {
	return GetPanelUpdateAutoState(con, d).Enabled
}

// SetPanelUpdateAutoEnabled persists the AUTO UPDATE toggle.
func SetPanelUpdateAutoEnabled(con *sql.DB, d db.Dialect, enabled bool) error {
	v := "0"
	if enabled {
		v = "1"
	}
	return settingsSet(con, d, PanelUpdateAutoEnabledKey, v)
}

// GetPanelUpdateAutoAppliedVersion returns the remote version the panel
// auto-installed last ("" when it never auto-installed one).
func GetPanelUpdateAutoAppliedVersion(con *sql.DB, d db.Dialect) string {
	return GetPanelUpdateAutoState(con, d).AppliedVersion
}

// SetPanelUpdateAutoAppliedVersion records the remote version the panel just
// auto-installed. The next tick skips a manifest that still advertises this
// exact version.
func SetPanelUpdateAutoAppliedVersion(con *sql.DB, d db.Dialect, version string) error {
	return settingsSet(con, d, PanelUpdateAutoAppliedKey, strings.TrimSpace(version))
}

// SetPanelUpdateAutoResult persists one background (or manual) check result.
// available=nil means the check failed (see lastErr); the previous remote
// version is kept only when remote != "" so a failed tick doesn't blank the
// "last known remote" the Panel tab shows.
func SetPanelUpdateAutoResult(con *sql.DB, d db.Dialect, checkedAt time.Time, local, remote string, available *bool, lastErr string) error {
	utc := checkedAt.UTC().Format(PanelUpdateAutoTimeLayout)
	pairs := map[string]string{
		PanelUpdateAutoLastCheckKey: utc,
		PanelUpdateAutoLastErrorKey: strings.TrimSpace(lastErr),
		PanelUpdateAutoLastLocalKey: strings.TrimSpace(local),
	}
	if strings.TrimSpace(remote) != "" {
		pairs[PanelUpdateAutoLastRemoteKey] = strings.TrimSpace(remote)
	}
	if available != nil {
		if *available {
			pairs[PanelUpdateAutoLastAvailKey] = "1"
		} else {
			pairs[PanelUpdateAutoLastAvailKey] = "0"
		}
	} else {
		pairs[PanelUpdateAutoLastAvailKey] = ""
	}
	for k, v := range pairs {
		if err := settingsSet(con, d, k, v); err != nil {
			return err
		}
	}
	return nil
}
