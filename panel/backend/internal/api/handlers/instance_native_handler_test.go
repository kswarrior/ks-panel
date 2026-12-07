package handlers

import (
	"strings"
	"testing"

	"github.com/example/kspanel/internal/permissions"
)

func TestSanitizeInstancePermissions(t *testing.T) {
	got, err := sanitizeInstancePermissions([]string{
		" USERS_VIEW ", permissions.InstancesControlKey, permissions.UsersViewKey, "",
		permissions.InstancesStartKey, permissions.InstancesOwnKey,
	})
	if err != nil {
		t.Fatalf("sanitize: %v", err)
	}
	want := []string{
		permissions.InstancesControlKey,
		permissions.InstancesOwnKey,
		permissions.InstancesStartKey,
		permissions.UsersViewKey,
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("sanitize = %v, want sorted unique panel keys %v", got, want)
	}
	for _, key := range []string{"control.console", "user.read", "root.everything"} {
		if _, err := sanitizeInstancePermissions([]string{permissions.UsersViewKey, key}); err == nil {
			t.Fatalf("non-panel permission %q must be rejected", key)
		}
	}
	empty, err := sanitizeInstancePermissions(nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("nil input = (%v,%v), want empty non-nil slice", empty, err)
	}
}

func TestInstanceAccessAllowsPanelKeys(t *testing.T) {
	unrestricted := instanceAccess{Allowed: true, Unrestricted: true}
	if !unrestricted.allows(permissions.UsersViewKey) {
		t.Fatal("unrestricted access must grant every key")
	}
	denied := instanceAccess{Allowed: false, Unrestricted: true}
	if denied.allows(permissions.UsersViewKey) {
		t.Fatal("denied access must not grant keys")
	}
	umbrella := instanceAccess{Allowed: true, Permissions: []string{permissions.ManageUsersKey}}
	if !umbrella.allows(permissions.UsersViewKey) || !umbrella.allows(permissions.UsersDeleteKey) {
		t.Fatal("area umbrella must imply its action keys")
	}
	if umbrella.allows(permissions.InstancesStartKey) {
		t.Fatal("area umbrella must not grant another area")
	}
	control := instanceAccess{Allowed: true, Permissions: []string{permissions.InstancesControlKey}}
	if !control.allows(permissions.InstancesStartKey) {
		t.Fatal("INSTANCES_CONTROL must imply its sub-keys")
	}
	if control.allows(permissions.InstancesEditKey) {
		t.Fatal("INSTANCES_CONTROL must not grant edit")
	}
	granular := instanceAccess{Allowed: true, Permissions: []string{permissions.InstancesStartKey}}
	if !granular.allows(permissions.InstancesStartKey) {
		t.Fatal("granular key must grant itself")
	}
	if granular.allows(permissions.InstancesStopKey) {
		t.Fatal("granular key must not grant siblings")
	}
}

func TestInstanceDBPassword(t *testing.T) {
	got, err := instanceDBPassword("")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(got) != 24 {
		t.Fatalf("generated length = %d, want 24", len(got))
	}
	if strings.ContainsAny(got, "0O1lI") {
		t.Fatalf("generated password contains ambiguous characters: %q", got)
	}
	if got, err := instanceDBPassword("supplied-pass"); err != nil || got != "supplied-pass" {
		t.Fatalf("supplied = (%q,%v)", got, err)
	}
	for _, bad := range []string{"short", strings.Repeat("a", 129), "has\x00nul"} {
		if _, err := instanceDBPassword(bad); err == nil {
			t.Fatalf("password %q must be rejected", bad)
		}
	}
}

func TestDefaultInstanceDBUsername(t *testing.T) {
	got := defaultInstanceDBUsername(42, "game_data")
	if got != "ks42_game_data" {
		t.Fatalf("username = %q", got)
	}
	long := defaultInstanceDBUsername(42, strings.Repeat("a", 32))
	if len(long) > 32 {
		t.Fatalf("username too long: %d", len(long))
	}
	if strings.HasSuffix(long, "_") {
		t.Fatalf("username must not end in underscore: %q", long)
	}
}

func TestInstanceControlEnabled(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  string
		key  string
		def  bool
		want bool
	}{
		{"missing block allows", "", "show_users_page", true, true},
		{"missing key default", "instance_controls:\n  show_ports_page: false\n", "show_users_page", true, true},
		{"explicit true", "instance_controls:\n  show_databases_page: true\n", "show_databases_page", false, true},
		{"explicit false", "instance_controls:\n  show_databases_page: false\n", "show_databases_page", true, false},
		{"json config", `{"instance_controls":{"show_users_page":false}}`, "show_users_page", true, false},
		{"unparseable falls back", "instance_controls: [", "show_users_page", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := instanceControlEnabled(tc.cfg, tc.key, tc.def); got != tc.want {
				t.Fatalf("instanceControlEnabled(%q,%q,%v) = %v, want %v", tc.cfg, tc.key, tc.def, got, tc.want)
			}
		})
	}
}
