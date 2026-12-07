package handlers

import (
	"strings"
	"testing"

	"github.com/example/kspanel/internal/permissions"
)

func TestSanitizeInstancePermissions(t *testing.T) {
	got, err := sanitizeInstancePermissions([]string{
		" " + InstPermUserRead + " ", InstPermControlStart, InstPermControlStart, "",
		InstPermFileRead, InstPermDatabaseDelete,
	})
	if err != nil {
		t.Fatalf("sanitize: %v", err)
	}
	want := []string{
		InstPermDatabaseDelete,
		InstPermControlStart,
		InstPermFileRead,
		InstPermUserRead,
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("sanitize = %v, want sorted unique catalog keys %v", got, want)
	}
	for _, key := range []string{
		permissions.UsersViewKey,
		permissions.InstancesStartKey,
		"root.everything",
	} {
		if _, err := sanitizeInstancePermissions([]string{InstPermUserRead, key}); err == nil {
			t.Fatalf("non-instance permission %q must be rejected", key)
		}
	}
	empty, err := sanitizeInstancePermissions(nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("nil input = (%v,%v), want empty non-nil slice", empty, err)
	}
}

func TestInstanceAccessExactMatch(t *testing.T) {
	unrestricted := instanceAccess{Allowed: true, Unrestricted: true}
	if !unrestricted.allows(InstPermUserRead) {
		t.Fatal("unrestricted access must grant every key")
	}
	denied := instanceAccess{Allowed: false, Unrestricted: true}
	if denied.allows(InstPermUserRead) {
		t.Fatal("denied access must not grant keys")
	}
	granted := instanceAccess{Allowed: true, Permissions: []string{InstPermControlStart}}
	if !granted.allows(InstPermControlStart) {
		t.Fatal("granted key must grant itself")
	}
	if granted.allows(InstPermControlStop) {
		t.Fatal("instance permissions have no umbrella; siblings must not be implied")
	}
	legacy := instanceAccess{Allowed: true, Permissions: []string{permissions.ManageUsersKey}}
	if legacy.allows(InstPermUserRead) {
		t.Fatal("panel-wide keys must not grant instance permissions")
	}
}

func TestInstancePermissionCatalogIntegrity(t *testing.T) {
	seen := make(map[string]bool, len(instancePermissionCatalog))
	for _, def := range instancePermissionCatalog {
		if def.Key == "" || def.Label == "" || def.Group == "" {
			t.Fatalf("incomplete catalog row: %+v", def)
		}
		if seen[def.Key] {
			t.Fatalf("duplicate catalog key %q", def.Key)
		}
		seen[def.Key] = true
		if !isInstancePermissionKey(def.Key) {
			t.Fatalf("catalog key %q missing from key set", def.Key)
		}
	}
	for _, key := range defaultInstancePermissions {
		if !isInstancePermissionKey(key) {
			t.Fatalf("default permission %q missing from catalog", key)
		}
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
