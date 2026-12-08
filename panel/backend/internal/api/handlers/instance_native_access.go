// Package handlers: instance_native_access.go is the shared access resolver
// for the native instance control pages (Users, Databases). It keeps the
// owner/all/unrestricted semantics used by the guarded library pages and
// additionally understands instance_users membership so a linked account can
// be granted page-specific permissions later.

package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/specyaml"
)

// instanceAccess is the caller's resolved access to one instance.
//   - Unrestricted: owner, All scope, legacy caller with no instance scope,
//     or an unauthenticated internal call. Every permission is granted.
//   - Allowed + Permissions: linked instance_users member. Only the listed
//     panel permission keys are granted.
//   - !Allowed: no access.
type instanceAccess struct {
	Allowed      bool
	Unrestricted bool
	Permissions  []string
}

// allows reports whether the access grants the given instance permission key.
// Instance permissions are an exact-match catalog: there are no umbrellas.
func (a instanceAccess) allows(perm string) bool {
	if !a.Allowed {
		return false
	}
	if a.Unrestricted {
		return true
	}
	for _, p := range a.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

// allowsAny reports whether the access grants at least one of the supplied
// keys. It backs transitional checks where a legacy key keeps granting the
// capability the granular key now names explicitly.
func (a instanceAccess) allowsAny(perms ...string) bool {
	for _, perm := range perms {
		if a.allows(perm) {
			return true
		}
	}
	return false
}

// resolveInstanceAccess resolves one user's access to an instance row.
func resolveInstanceAccess(con *sql.DB, inst *models.Instance, uid int64) (instanceAccess, error) {
	if uid == 0 {
		return instanceAccess{Allowed: true, Unrestricted: true}, nil
	}
	checker := permissions.NewChecker(con)
	hasOwn, hasAll, err := checker.HasScope(uid, permissions.InstancesOwnKey, permissions.InstancesAllKey, permissions.ManageInstancesKey)
	if err != nil {
		return instanceAccess{}, err
	}
	if hasAll || inst.OwnerID == uid {
		return instanceAccess{Allowed: true, Unrestricted: true}, nil
	}
	perms, linked, err := repository.NewInstanceUserRepository(con).Permissions(inst.ID, uid)
	if err != nil {
		return instanceAccess{}, err
	}
	if linked {
		return instanceAccess{Allowed: true, Permissions: perms}, nil
	}
	// Legacy global instance managers (any Instances-area key, not just
	// Own/All) keep the historical full-access behaviour. A caller with NO
	// global instance permission and no membership is denied — otherwise
	// removing the route-level global gate would expose every instance to
	// any authenticated user.
	hasGlobal, gerr := checker.HasAnyPermission(uid, instanceAreaKeys()...)
	if gerr != nil {
		return instanceAccess{}, gerr
	}
	if !hasOwn && hasGlobal {
		return instanceAccess{Allowed: true, Unrestricted: true}, nil
	}
	return instanceAccess{}, nil
}

// loadInstancePageAccess loads the route instance, resolves the caller's
// access and enforces the instance_controls flag backing the native page.
// On failure it writes the response and returns ok=false; the caller owns
// con and must Close it on success.
func loadInstancePageAccess(w http.ResponseWriter, r *http.Request, controlKey, pageSlug string) (*sql.DB, *models.Instance, instanceAccess, bool) {
	con, inst, ok := fetchGuardInstance(w, r)
	if !ok {
		return nil, nil, instanceAccess{}, false
	}
	uid, _ := UserIDFromContext(r)
	access, err := resolveInstanceAccess(con, inst, uid)
	if err != nil {
		con.Close()
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return nil, nil, instanceAccess{}, false
	}
	if !access.Allowed {
		con.Close()
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return nil, nil, instanceAccess{}, false
	}
	if !instanceControlEnabled(inst.Config, controlKey, true) {
		con.Close()
		writeGuardPageDenied(w, inst, pageSlug)
		return nil, nil, instanceAccess{}, false
	}
	return con, inst, access, true
}

// instanceControlEnabled reads a boolean instance_controls flag. A missing or
// unparseable block/key falls back to def (allow-all by default), matching the
// SPA's resolveInstanceControls behaviour.
func instanceControlEnabled(configJSON, key string, def bool) bool {
	configJSON = strings.TrimSpace(configJSON)
	if configJSON == "" {
		return def
	}
	root, err := specyaml.Parse(configJSON)
	if err != nil {
		return def
	}
	ic, _ := root["instance_controls"].(map[string]any)
	if ic == nil {
		return def
	}
	if v, ok := ic[key].(bool); ok {
		return v
	}
	return def
}
