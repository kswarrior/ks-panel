// Package handlers: privilege_guard.go prevents privilege amplification on
// the user/role admin surfaces. A caller allowed to edit users or roles must
// never be able to grant MORE than they already hold: without this check a
// role carrying only USERS_EDIT could assign the built-in admin role to
// itself (or create a user with it), and a role carrying only ROLES_EDIT
// could add ACCESS_ADMIN_PANEL to its own role. Both are direct paths from a
// delegated moderator to full panel control.
//
// The rule enforced here is "granted ⊆ effective": every permission key
// written to a role (or inherited through a role assigned to a user) must be
// one the caller effectively holds. Effective permissions expand group
// umbrellas (MANAGE_USERS ⇒ USERS_VIEW/CREATE/EDIT/DELETE + scope keys) and
// sub-umbrellas (INSTANCES_CONTROL ⇒ INSTANCES_START/STOP/...) so a legacy
// umbrella-only admin keeps working unchanged.

package handlers

import (
	"database/sql"
	"fmt"

	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
)

// expandEffectivePermissions turns a raw permission-key list into the full
// set of capabilities it implies. Umbrella and sub-umbrella keys expand to
// their children; unknown keys are preserved verbatim (they are dropped by
// the role repository anyway, so they can never become real grants).
func expandEffectivePermissions(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		if k != "" {
			set[k] = true
		}
	}
	// A single pass suffices: Group.AllKeys already includes the sub-key
	// children, and SubKeys parents are themselves members of the group.
	for _, g := range permissions.AllGroups() {
		if g.Umbrella != "" && set[g.Umbrella] {
			for _, k := range g.AllKeys() {
				set[k] = true
			}
		}
		for parent, children := range g.SubKeys {
			if !set[parent] {
				continue
			}
			for _, k := range children {
				set[k] = true
			}
		}
	}
	return set
}

// callerEffectivePermissions loads the caller's permission keys and expands
// umbrellas/sub-umbrellas into the effective capability set.
func callerEffectivePermissions(con *sql.DB, callerUID int64) (map[string]bool, error) {
	keys, err := permissions.NewChecker(con).ListUserPermissions(callerUID)
	if err != nil {
		return nil, err
	}
	return expandEffectivePermissions(keys), nil
}

// ensureCanGrantPermissions fails closed unless every requested key is
// effectively held by the caller. Unknown keys (absent from the permissions
// table) are ignored: the repository drops them during role writes, so they
// cannot grant anything.
func ensureCanGrantPermissions(con *sql.DB, callerUID int64, requested []string) error {
	if len(requested) == 0 {
		return nil
	}
	effective, err := callerEffectivePermissions(con, callerUID)
	if err != nil {
		return err
	}
	known, err := knownPermissionKeys(con)
	if err != nil {
		return err
	}
	for _, key := range requested {
		if key == "" || !known[key] {
			continue
		}
		if !effective[key] {
			return fmt.Errorf("forbidden: cannot grant permission %q you do not hold", key)
		}
	}
	return nil
}

// ensureCanManageUser fails closed unless the caller effectively holds every
// permission carried by the TARGET USER'S CURRENT role. Without it a
// delegated user editor could reset the password (or delete/suspend) a more
// privileged account by first downgrading its role in the same request, then
// signing in with the new password. Self-management passes because a user's
// own role is by definition within their effective permission set.
func ensureCanManageUser(con *sql.DB, callerUID, targetUID int64) error {
	roleID, err := repository.NewUserRepository(con).GetRoleID(targetUID)
	if err != nil {
		return fmt.Errorf("user not found")
	}
	return ensureCanAssignRole(con, callerUID, roleID)
}

// ensureCanAssignRole fails closed unless the caller effectively holds every
// permission the target role carries. This is the guard that stops a user
// editor from promoting an account to a more privileged role than their own.
func ensureCanAssignRole(con *sql.DB, callerUID, roleID int64) error {
	role, err := repository.NewRoleRepository(con).GetRoleByID(roleID)
	if err != nil || role == nil {
		return fmt.Errorf("role not found")
	}
	return ensureCanGrantPermissions(con, callerUID, role.Permissions)
}

// knownPermissionKeys returns the set of permission keys that actually exist
// in the permissions table.
func knownPermissionKeys(con *sql.DB) (map[string]bool, error) {
	perms, err := repository.NewPermissionRepository(con).ListPermissions()
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(perms))
	for _, p := range perms {
		out[p.Key] = true
	}
	return out, nil
}
