package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/example/kspanel/internal/config"
	"github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/version"
)

// ---- Panel auto-update checks (background recheck, no visit required) ----
// The panel always re-fetches version.json every five minutes because it is
// just a small manifest read. A ticker in cli/launch.go calls
// PanelAutoCheckTick(), which enforces the interval and persists the result
// in the settings KV — so the "update available" state stays fresh even if
// nobody opens the System page for weeks.
//
// On top of that the operator can switch AUTO UPDATE on (System → Panel →
// Update Channel). While it is on, PanelAutoApplyTick() re-checks the
// manifest every 25 seconds and installs a published update by itself — no
// confirmation dialog, no waiting for a maintenance window. The toggle lives
// in the settings KV (repository.PanelUpdateAutoEnabledKey) so it survives a
// restart, and the "last auto-applied version" guard makes sure a broken
// publish (a binary that does not report the manifest's version) can never
// hot-loop the same download every 25 seconds.

// panelAutoApplyInFlight guards the auto-apply path: downloading + swapping
// the binary takes far longer than the 25s tick, so only one automatic
// update may run at a time.
var panelAutoApplyInFlight atomic.Bool

// panelAutoFailureAuditAt throttles the audit row written for a failed
// auto-install. The retry cadence is 25 seconds, so an unfixable failure
// (unwritable binary dir, broken publish) would otherwise write one activity
// row every 25 seconds. The panel log still gets every attempt.
var panelAutoFailureAuditAt atomic.Int64

// panelAutoFailureAuditInterval is the minimum gap between two failure
// audit rows for the automatic update path.
const panelAutoFailureAuditInterval = 5 * time.Minute

// panelUpdateAutoResponse is the GET/PUT /api/system/update-auto payload.
type panelUpdateAutoResponse struct {
	// Enabled mirrors the AUTO UPDATE toggle.
	Enabled bool `json:"enabled"`
	// IntervalSeconds is the re-check cadence while Enabled is true.
	IntervalSeconds int `json:"interval_seconds"`
	// AppliedVersion is the remote version the panel auto-installed last.
	AppliedVersion string `json:"applied_version,omitempty"`
}

// recordPanelUpdateCheckResult persists one check outcome (manual or
// background) so the Panel tab's "last checked …" line stays truthful even
// when the check was triggered by the ticker instead of a page visit.
// Best-effort: never fails the caller — a settings-write error is logged.
func recordPanelUpdateCheckResult(local, remote string, available *bool, lastErr string) {
	con, err := repository.OpenDB()
	if err != nil {
		return
	}
	defer con.Close()
	cfg := config.DatabaseConfig()
	d, derr := db.NewDialect(cfg.Engine)
	if derr != nil {
		return
	}
	_ = repository.SetPanelUpdateAutoResult(con, d, time.Now().UTC(),
		strings.TrimSpace(local), strings.TrimSpace(remote), available, lastErr)
}

// panelUpdateAutoDialect opens a DB connection and resolves the dialect for
// the settings-KV helpers. Returns nil when either step fails.
func panelUpdateAutoDialect() (*sql.DB, db.Dialect, error) {
	con, err := repository.OpenDB()
	if err != nil {
		return nil, nil, err
	}
	cfg := config.DatabaseConfig()
	d, derr := db.NewDialect(cfg.Engine)
	if derr != nil {
		con.Close()
		return nil, nil, derr
	}
	return con, d, nil
}

// PanelAutoUpdateEnabled reports whether the AUTO UPDATE toggle is on.
// A missing/corrupt settings row reads as disabled — the panel never
// self-updates unless an operator explicitly opted in.
func PanelAutoUpdateEnabled() bool {
	con, d, err := panelUpdateAutoDialect()
	if err != nil {
		return false
	}
	defer con.Close()
	return repository.GetPanelUpdateAutoEnabled(con, d)
}

// panelAutoUpdateAppliedVersion returns the remote version the panel
// auto-installed last ("" when it never auto-installed one).
func panelAutoUpdateAppliedVersion() string {
	con, d, err := panelUpdateAutoDialect()
	if err != nil {
		return ""
	}
	defer con.Close()
	return repository.GetPanelUpdateAutoAppliedVersion(con, d)
}

// recordAutoUpdateAppliedVersion persists the version the panel just
// auto-installed. It is written BEFORE the relaunch so the freshly started
// panel never downloads the same release again.
func recordAutoUpdateAppliedVersion(v string) {
	con, d, err := panelUpdateAutoDialect()
	if err != nil {
		log.Println("panel auto-update: persist applied version:", err)
		return
	}
	defer con.Close()
	if err := repository.SetPanelUpdateAutoAppliedVersion(con, d, v); err != nil {
		log.Println("panel auto-update: persist applied version:", err)
	}
}

// PanelAutoCheckTick performs one background recheck when the fixed
// five-minute interval has elapsed since the last stored check. Called from
// the launch ticker; swallows all errors so the goroutine never dies.
// Returns true when a network check was attempted.
func PanelAutoCheckTick() bool {
	con, err := repository.OpenDB()
	if err != nil {
		return false
	}
	cfg := config.DatabaseConfig()
	d, derr := db.NewDialect(cfg.Engine)
	if derr != nil {
		con.Close()
		return false
	}
	st := repository.GetPanelUpdateAutoState(con, d)
	con.Close()
	if st.LastCheckAt != nil {
		if time.Since(*st.LastCheckAt) < time.Duration(repository.DefaultPanelUpdateAutoInterval)*time.Minute {
			return false
		}
	}
	local := version.Snapshot()
	manifest, ferr := fetchUpdateManifest()
	if ferr != nil {
		recordPanelUpdateCheckResult(local.Version, "", nil, ferr.Error())
		log.Printf("panel auto-update check failed: %v", ferr)
		return true
	}
	avail := semverGreater(manifest.Version, local.Version)
	availCopy := avail
	recordPanelUpdateCheckResult(local.Version, manifest.Version, &availCopy, "")
	if avail {
		log.Printf("panel auto-update check: v%s available (local v%s)", manifest.Version, local.Version)
	}
	return true
}

// PanelAutoApplyTick runs one automatic-update cycle. It is a no-op unless
// the AUTO UPDATE toggle is on; when it is on it re-checks the release
// manifest and — if a newer version is published — stages, verifies and swaps
// the binary and relaunches the panel, without asking anybody. Driven by the
// 25-second ticker in cli/launch.go, so a failed download is retried on the
// next tick. Returns true when a manifest check was attempted.
func PanelAutoApplyTick() bool {
	if !PanelAutoUpdateEnabled() {
		return false
	}
	local := version.Snapshot()
	manifest, ferr := fetchUpdateManifest()
	if ferr != nil {
		recordPanelUpdateCheckResult(local.Version, "", nil, ferr.Error())
		log.Printf("panel auto-update: manifest fetch failed: %v", ferr)
		return false
	}
	avail := semverGreater(manifest.Version, local.Version)
	availCopy := avail
	recordPanelUpdateCheckResult(local.Version, manifest.Version, &availCopy, "")
	if !avail {
		return true
	}
	if applied := panelAutoUpdateAppliedVersion(); applied != "" && applied == manifest.Version {
		// This exact version was already auto-installed (the published
		// binary does not report the manifest's version). Never download it
		// again — that would hot-loop every 25 seconds.
		log.Printf("panel auto-update: v%s was already auto-applied, skipping", manifest.Version)
		return true
	}
	log.Printf("panel auto-update: v%s available (local v%s) — installing", manifest.Version, local.Version)
	startAutoPanelUpdate(manifest.Version)
	return true
}

// startAutoPanelUpdate kicks the automatic install of remoteVersion off in
// the background. Only one auto-update may be in flight at a time.
func startAutoPanelUpdate(remoteVersion string) {
	if !panelAutoApplyInFlight.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer panelAutoApplyInFlight.Store(false)
		runAutoPanelUpdate(remoteVersion)
	}()
}

// runAutoPanelUpdate downloads + verifies + swaps the release binary and
// relaunches the panel — the same path the scheduled update-window runner
// uses, minus the maintenance-window / online-user guards (auto-update is
// explicitly opted in). On any staging failure the live binary is untouched
// and the next 25s tick retries.
func runAutoPanelUpdate(remoteVersion string) {
	exe, logLines, serr := stagePanelBinary("update")
	if serr != nil {
		msg := serr.Error()
		if sf, ok := serr.(*stageFailure); ok && sf.IsVerify {
			msg = "checksum failure: " + sf.Msg
		}
		log.Printf("panel auto-update: stage failed: %v", serr)
		if last := time.Unix(0, panelAutoFailureAuditAt.Load()); time.Since(last) >= panelAutoFailureAuditInterval {
			panelAutoFailureAuditAt.Store(time.Now().UnixNano())
			recordSystemActivity(models.ActivityCategorySystem, "self_update", "auto",
				fmt.Sprintf("auto panel update to v%s failed: %s (live binary untouched)", remoteVersion, msg))
		}
		return
	}
	// Record the installed version BEFORE the relaunch: this process exits
	// right after, and the freshly started panel must not download the very
	// same release again.
	recordAutoUpdateAppliedVersion(remoteVersion)
	recordSystemActivity(models.ActivityCategorySystem, "self_update", "auto",
		fmt.Sprintf("auto panel update to v%s applied, relaunching", remoteVersion))
	time.Sleep(600 * time.Millisecond)
	if err := relaunchPanel(exe, logLines); err != nil {
		log.Printf("panel auto-update relaunch failed: %v", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// PanelUpdateAutoStateHandler answers GET /api/system/update-auto: the
// current AUTO UPDATE toggle plus the re-check cadence it runs at.
func PanelUpdateAutoStateHandler(w http.ResponseWriter, r *http.Request) {
	con, d, err := panelUpdateAutoDialect()
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer con.Close()
	st := repository.GetPanelUpdateAutoState(con, d)
	writeJSON(w, panelUpdateAutoResponse{
		Enabled:         st.Enabled,
		IntervalSeconds: repository.DefaultPanelUpdateAutoApplyInterval,
		AppliedVersion:  st.AppliedVersion,
	})
}

// PanelUpdateAutoToggleHandler answers PUT /api/system/update-auto: it
// persists the AUTO UPDATE toggle and audit-logs the change. Enabling the
// toggle kicks off an immediate check so a published update is installed
// without waiting for the next tick.
func PanelUpdateAutoToggleHandler(w http.ResponseWriter, r *http.Request) {
	var dto struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	con, d, err := panelUpdateAutoDialect()
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if err := repository.SetPanelUpdateAutoEnabled(con, d, dto.Enabled); err != nil {
		con.Close()
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	con.Close()
	RecordActivity(r, repository.ActivityInput{
		Category: models.ActivityCategorySystem,
		Action:   "panel_update_auto_toggle",
		Message: fmt.Sprintf("%s panel auto-update (re-check every %ds)",
			map[bool]string{true: "enabled", false: "disabled"}[dto.Enabled],
			repository.DefaultPanelUpdateAutoApplyInterval),
	})
	if dto.Enabled {
		go PanelAutoApplyTick()
	}
	writeJSON(w, panelUpdateAutoResponse{
		Enabled:         dto.Enabled,
		IntervalSeconds: repository.DefaultPanelUpdateAutoApplyInterval,
	})
}
