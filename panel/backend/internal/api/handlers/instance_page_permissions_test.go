package handlers

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizePagePermissions(t *testing.T) {
	got, err := normalizePagePermissions(`["files.read", {"key":"files.update","label":"Write files"}]`)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	var entries []instancePagePermission
	if err := json.Unmarshal([]byte(got), &entries); err != nil {
		t.Fatalf("decode %q: %v", got, err)
	}
	if len(entries) != 2 || entries[0].Key != "files.read" || entries[1].Label != "Write files" {
		t.Fatalf("unexpected canonical permissions: %s", got)
	}
	for _, bad := range []string{
		`"files.read"`,
		`["files.read","files.read"]`,
		`["not.a.real.key"]`,
		`[{"label":"missing key"}]`,
		`[{"key":""}]`,
	} {
		if _, err := normalizePagePermissions(bad); err == nil {
			t.Fatalf("expected rejection for %q", bad)
		}
	}
	if got, err := normalizePagePermissions("  "); err != nil || got != "" {
		t.Fatalf("empty rule should stay empty, got %q err %v", got, err)
	}
}

func TestNormalizePageNavigation(t *testing.T) {
	got, err := normalizePageNavigation(`{"visible_if":["files.read"],"hidden":true}`)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	var nav instancePageNavigation
	if err := json.Unmarshal([]byte(got), &nav); err != nil {
		t.Fatalf("decode %q: %v", got, err)
	}
	if !nav.Hidden || len(nav.VisibleIf) != 1 || nav.VisibleIf[0] != "files.read" {
		t.Fatalf("unexpected canonical navigation: %s", got)
	}
	for _, bad := range []string{
		`[]`,
		`{"visible_if":["bogus.key"]}`,
		`{"visible_if":[""]}`,
		`{"hidden":true,"extra":1}`,
	} {
		if _, err := normalizePageNavigation(bad); err == nil {
			t.Fatalf("expected rejection for %q", bad)
		}
	}
}

func TestNormalizeSubPagesAccessCanonicalizes(t *testing.T) {
	raw := `[{"path":"edit","name":"Edit","content_type":"html","permissions":"[{\"key\":\"files.read\"}]","navigation":"{\"visible_if\":[\"files.read\"],\"hidden\":true}"}]`
	if err := validateSubPages(raw); err != nil {
		t.Fatalf("validate: %v", err)
	}
	got, err := normalizeSubPagesAccess(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	var subs []instancePageSubPage
	if err := json.Unmarshal([]byte(got), &subs); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(subs) != 1 || subs[0].Permissions != `[{"key":"files.read"}]` {
		t.Fatalf("sub permissions not canonicalized: %q", subs[0].Permissions)
	}
	if !strings.Contains(subs[0].Navigation, `"hidden":true`) {
		t.Fatalf("sub navigation not canonicalized: %q", subs[0].Navigation)
	}
	if got, err := normalizeSubPagesAccess(""); err != nil || got != "" {
		t.Fatalf("empty should stay empty, got %q err %v", got, err)
	}
}

func TestSpecPageAllowedAnyOfAndSubOverride(t *testing.T) {
	member := instanceAccess{Allowed: true, Permissions: []string{"files.read"}}
	denied := instanceAccess{Allowed: true, Permissions: []string{"terminal.access"}}
	row := &specPageRow{
		slug:        "files",
		enabled:     true,
		permissions: `[{"key":"files.read"},{"key":"files.update"}]`,
		navigation:  `{"visible_if":["files.update"],"hidden":false}`,
		subPages: []specSubPage{{
			Path:        "edit",
			Permissions: `[{"key":"terminal.access"}]`,
			Navigation:  `{"hidden":true}`,
		}},
	}
	if !specPageAllowed(member, row, nil) {
		t.Fatal("page should allow any-of permission")
	}
	if specPageAllowed(denied, row, nil) {
		t.Fatal("page should deny missing permission")
	}
	if specPageAllowed(member, row, &row.subPages[0]) {
		t.Fatal("sub-page permission must override the parent")
	}
	if specPageAllowed(instanceAccess{Allowed: false}, row, nil) {
		t.Fatal("disallowed member must fail closed")
	}
	if !specPageAllowed(instanceAccess{Allowed: true, Unrestricted: true}, row, nil) {
		t.Fatal("unrestricted caller must pass")
	}
}

func TestSpecPageNavVisible(t *testing.T) {
	full := instanceAccess{Allowed: true, Permissions: []string{"files.read", "files.update"}}
	partial := instanceAccess{Allowed: true, Permissions: []string{"files.read"}}
	row := &specPageRow{
		slug:        "files",
		enabled:     true,
		permissions: `[{"key":"files.read"}]`,
		navigation:  `{"visible_if":["files.read","files.update"],"hidden":false}`,
	}
	if !specPageNavVisible(full, row, nil) {
		t.Fatal("all visible_if keys held should show the tab")
	}
	if specPageNavVisible(partial, row, nil) {
		t.Fatal("missing any visible_if key must hide the tab")
	}
	hidden := &specPageRow{slug: "secret", enabled: true, navigation: `{"hidden":true}`}
	if specPageNavVisible(full, hidden, nil) {
		t.Fatal("hidden page must not render in navigation")
	}
	if !specPageAllowed(full, hidden, nil) {
		t.Fatal("hidden must not block direct URL access")
	}
}

func TestSpecActionAllowedExplicitAndDerived(t *testing.T) {
	filesRead := instanceAccess{Allowed: true, Permissions: []string{"files.read"}}
	terminal := instanceAccess{Allowed: true, Permissions: []string{"terminal.access"}}
	row := &specPageRow{slug: "files", enabled: true}
	if !specActionAllowed(filesRead, row, nil, map[string]any{"type": "read_file"}) {
		t.Fatal("read_file should derive files.read")
	}
	if specActionAllowed(filesRead, row, nil, map[string]any{"type": "shell"}) {
		t.Fatal("shell should derive terminal.access")
	}
	if !specActionAllowed(terminal, row, nil, map[string]any{"type": "read_file", "permission": "terminal.access"}) {
		t.Fatal("explicit permission must override the derived key")
	}
	if specActionAllowed(filesRead, row, nil, map[string]any{"type": "read_file", "permission": "files.update"}) {
		t.Fatal("explicit permission must be enforced")
	}
}

func TestFilterInstanceConfigForAccess(t *testing.T) {
	config := `{"pages":[
	  {"slug":"files","permissions":"[{\"key\":\"files.read\"}]","actions":[
	    {"name":"read","type":"read_file"},
	    {"name":"shell","type":"shell"}
	  ],"sub_pages":[
	    {"path":"edit","name":"Edit","permissions":"[{\"key\":\"files.update\"}]"},
	    {"path":"view","name":"View"}
	  ]},
	  {"slug":"admin","permissions":"[{\"key\":\"terminal.access\"}]","actions":[{"name":"shell","type":"shell"}]}
	]}`
	access := instanceAccess{Allowed: true, Permissions: []string{"files.read"}}
	filtered := filterInstanceConfigForAccess(config, access)
	if strings.Contains(filtered, "slug: admin") {
		t.Fatalf("admin page leaked: %s", filtered)
	}
	if !strings.Contains(filtered, "slug: files") || !strings.Contains(filtered, "name: read") {
		t.Fatalf("allowed page/action missing: %s", filtered)
	}
	if strings.Contains(filtered, "name: shell") {
		t.Fatalf("disallowed action leaked: %s", filtered)
	}
	if strings.Contains(filtered, "path: edit") {
		t.Fatalf("sub-page permission not enforced: %s", filtered)
	}
	if !strings.Contains(filtered, "path: view") {
		t.Fatalf("permitted sub-page missing: %s", filtered)
	}
	if got := filterInstanceConfigForAccess(config, instanceAccess{Allowed: true, Unrestricted: true}); got != config {
		t.Fatal("unrestricted caller must receive config unchanged")
	}
	if got := filterInstanceConfigForAccess(config, instanceAccess{Allowed: true}); !strings.Contains(got, "pages: []") {
		t.Fatalf("caller with no keys should lose every restricted page: %s", got)
	}
}
