package handlers

// mod_status_handler.go — derived lifecycle status for one mod (M-lifecycle).
//
// The DB only stores the coarse `active` flag; the admin UI needs to tell
// "can be activated", "waiting for permission approval", "dependency blocked",
// "manifest no longer compatible" and "runtime failed" apart. This endpoint
// derives that state on demand from the manifest, grant rows, dependency graph
// and the engine's diagnostics registry.

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/modengine"
	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
	panelversion "github.com/example/kspanel/internal/version"
	"github.com/go-chi/chi/v5"
)

// Derived lifecycle states surfaced by GET /api/mods/{id}/status.
const (
	ModLifecycleInstalled    = "installed"
	ModLifecyclePending      = "pending"
	ModLifecycleReady        = "ready"
	ModLifecycleRunning      = "running"
	ModLifecycleError        = "error"
	ModLifecycleUpdating     = "updating"
	ModLifecycleIncompatible = "incompatible"
	ModLifecycleBlocked      = "blocked"
)

// modStatusEvaluation is the internal derivation result shared by the status
// endpoint and the mod list (which only needs State).
type modStatusEvaluation struct {
	State        string
	Reason       string
	Pending      int
	Dependencies []models.DependencyIssue
	Conflicts    []string
	Incompatible *models.IncompatibilityError
	Runtime      *modengine.ModRuntimeStatus
}

// evaluateModStatus derives the lifecycle state for one mod. `pending` is the
// number of ungranted permission rows (the list handler already computed it);
// installed is the full catalog used for dependency/conflict checks.
func evaluateModStatus(mod *models.Mod, pending int, installed []*models.Mod) modStatusEvaluation {
	ev := modStatusEvaluation{Pending: pending}
	if mod == nil {
		ev.State = ModLifecycleError
		ev.Reason = "mod not found"
		return ev
	}
	eng := modengine.Default()
	if st, ok := eng.ModStatus(mod.Slug); ok {
		ev.Runtime = &st
	}

	// A manifest that no longer validates after a panel upgrade is a real
	// state (usually requires.panel), not a server error. Any other schema
	// failure on a stored row is surfaced as an error.
	_, verr := models.ValidateManifest(mod.Manifest, models.ManifestValidationOptions{
		PanelVersion:  panelversion.Version,
		EngineVersion: models.CurrentEngineVersion,
		SDKVersion:    models.CurrentSDKVersion,
	})
	var inc *models.IncompatibilityError
	if verr != nil {
		if errors.As(verr, &inc) {
			ev.Incompatible = inc
		} else {
			ev.State = ModLifecycleError
			ev.Reason = verr.Error()
			return ev
		}
	}

	if mod.Active {
		if !eng.Enabled() {
			ev.State = ModLifecycleBlocked
			ev.Reason = "the mod engine is disabled"
			return ev
		}
		if ev.Runtime != nil && ev.Runtime.State == modengine.ModStateError {
			ev.State = ModLifecycleError
			ev.Reason = ev.Runtime.LastError
			return ev
		}
		ev.State = ModLifecycleRunning
		return ev
	}

	if ev.Incompatible != nil {
		ev.State = ModLifecycleIncompatible
		ev.Reason = ev.Incompatible.Error()
		return ev
	}

	ev.Dependencies = models.CheckDependencies(mod, installed, true)
	ev.Conflicts = models.CheckConflicts(mod, installed)
	if len(ev.Dependencies) > 0 || len(ev.Conflicts) > 0 {
		ev.State = ModLifecycleBlocked
		if len(ev.Dependencies) > 0 {
			ev.Reason = "unsatisfied dependencies"
		} else {
			ev.Reason = "conflicts with another installed mod"
		}
		return ev
	}
	if ev.Pending > 0 {
		ev.State = ModLifecyclePending
		ev.Reason = fmt.Sprintf("%d permission(s) awaiting approval", ev.Pending)
		return ev
	}
	if mod.EngineVersion < 2 {
		ev.State = ModLifecycleInstalled
	} else {
		ev.State = ModLifecycleReady
	}
	return ev
}

// modStatusResponse is the JSON body of GET /api/mods/{id}/status.
type modStatusResponse struct {
	ID            int64                        `json:"id"`
	Slug          string                       `json:"slug"`
	State         string                       `json:"state"`
	Reason        string                       `json:"reason,omitempty"`
	Active        bool                         `json:"active"`
	EngineMode    string                       `json:"engine_mode"`
	EngineEnabled bool                         `json:"engine_enabled"`
	GrantsPending int                          `json:"grants_pending"`
	Dependencies  []models.DependencyIssue     `json:"dependencies,omitempty"`
	Conflicts     []string                     `json:"conflicts,omitempty"`
	Incompatible  *models.IncompatibilityError `json:"incompatible,omitempty"`
	Runtime       *modengine.ModRuntimeStatus  `json:"runtime,omitempty"`
	LastHistory   *repository.ModUpgradeRecord `json:"last_history,omitempty"`
	CheckedAt     time.Time                    `json:"checked_at"`
}

// ModStatusHandler serves the derived lifecycle state for one mod. View-gated
// with the same ownership scoping as GetMod/History.
func ModStatusHandler(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	repo, closeFn := openModRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()

	mod, err := repo.GetMod(id)
	if err != nil {
		if errors.Is(err, repository.ErrModNotFound) {
			http.Error(w, "mod not found", http.StatusNotFound)
			return
		}
		logStatusError("GetMod", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if uid, _ := UserIDFromContext(r); uid != 0 && mod.OwnerID != uid {
		if con, perr := repository.OpenDB(); perr == nil {
			chk := permissions.NewChecker(con)
			hasOwn, hasAll, _ := chk.HasScope(uid, permissions.ModsOwnKey, permissions.ModsAllKey, permissions.ManageModsKey)
			con.Close()
			if !hasAll && hasOwn {
				http.Error(w, "forbidden: own-scope may only read mods you uploaded", http.StatusForbidden)
				return
			}
		}
	}

	perms, err := repo.ListModPermissions(id)
	if err != nil {
		logStatusError("ListModPermissions", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	pending := 0
	for _, p := range perms {
		if !p.Granted {
			pending++
		}
	}
	all, err := repo.ListMods()
	if err != nil {
		logStatusError("ListMods", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	installed := make([]*models.Mod, len(all))
	for i := range all {
		installed[i] = &all[i]
	}
	ev := evaluateModStatus(mod, pending, installed)

	resp := modStatusResponse{
		ID:            mod.ID,
		Slug:          mod.Slug,
		State:         ev.State,
		Reason:        ev.Reason,
		Active:        mod.Active,
		EngineMode:    modengine.Default().RunningMode(),
		EngineEnabled: modengine.Default().Enabled(),
		GrantsPending: ev.Pending,
		Dependencies:  ev.Dependencies,
		Conflicts:     ev.Conflicts,
		Incompatible:  ev.Incompatible,
		Runtime:       ev.Runtime,
		CheckedAt:     time.Now().UTC(),
	}

	// An upgrade/rollback writes a history row when it finishes; a future
	// async flow can insert an "updating" row first and this surfaces it.
	if rows, herr := repo.ListModHistory(id, 1); herr == nil && len(rows) > 0 {
		last := rows[0]
		resp.LastHistory = &last
		if last.Status == "updating" || last.Status == "upgrade_pending" {
			resp.State = ModLifecycleUpdating
			resp.Reason = "package update in progress"
		}
	}
	writeJSON(w, resp)
}

func logStatusError(what string, err error) {
	// Kept small so the handler file stays testable without a logger import
	// cycle; the panel's standard log package is fine here.
	log.Printf("ModStatusHandler %s error: %v", what, err)
}
