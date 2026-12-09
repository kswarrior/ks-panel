package modengine

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/example/kspanel/internal/models"
)

// writeTestFile creates dir/rel with content, making parent dirs as needed.
func writeTestFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func TestBundleURLFor(t *testing.T) {
	t.Run("default frontend entrypoint", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, dir, models.DefaultUIBundlePath, "var x = 1;")
		man := models.ModManifest{Slug: "demo"}
		got := bundleURLFor(man, dir, "demo", "1.2.3")
		want := "/api/mods/assets/demo/frontend/bundle.js?v=1.2.3"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("custom path is escaped", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, dir, "ui bundle/main.js", "var x = 1;")
		man := models.ModManifest{Slug: "demo", Entrypoints: models.ModEntrypoints{Frontend: "ui bundle/main.js"}}
		got := bundleURLFor(man, dir, "demo", "0.1")
		want := "/api/mods/assets/demo/ui%20bundle/main.js?v=0.1"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("missing file yields empty", func(t *testing.T) {
		if got := bundleURLFor(models.ModManifest{Slug: "demo"}, t.TempDir(), "demo", "1.0.0"); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})

	t.Run("directory is not a bundle", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "frontend", "bundle.js"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := bundleURLFor(models.ModManifest{Slug: "demo"}, dir, "demo", "1.0.0"); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})

	t.Run("traversal path is refused", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, dir, "secret.js", "x")
		for _, p := range []string{"../secret.js", "..", "/etc/passwd"} {
			man := models.ModManifest{Slug: "demo", Entrypoints: models.ModEntrypoints{Frontend: p}}
			if got := bundleURLFor(man, dir, "demo", "1.0.0"); got != "" {
				t.Errorf("frontend entrypoint %q: got %q, want empty", p, got)
			}
		}
	})

	t.Run("empty version falls back to 0", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, dir, models.DefaultUIBundlePath, "x")
		got := bundleURLFor(models.ModManifest{Slug: "demo"}, dir, "demo", "")
		want := "/api/mods/assets/demo/frontend/bundle.js?v=0"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestBuildPackageZip(t *testing.T) {
	manifestJSON := []byte(`{"name":"Demo","slug":"demo","version":"1.0.0","entrypoints":{"frontend":"ui/main.js"}}`)
	zipBytes, err := BuildPackageZip(manifestJSON, map[string][]byte{
		"ui/main.js":      []byte("window.demo = true;"),
		"backend/main.js": []byte("export function start() {}"),
	})
	if err != nil {
		t.Fatalf("BuildPackageZip: %v", err)
	}
	if !IsZipBytes(zipBytes) {
		t.Fatal("BuildPackageZip did not emit a zip")
	}
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	got := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open entry %s: %v", f.Name, err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read entry %s: %v", f.Name, err)
		}
		got[f.Name] = string(body)
	}
	if got[manifestName] != string(manifestJSON) {
		t.Fatalf("manifest entry mismatch: %q", got[manifestName])
	}
	if got["ui/main.js"] != "window.demo = true;" || got["backend/main.js"] != "export function start() {}" {
		t.Fatalf("file entries mismatch: %#v", got)
	}
}

func TestResolveScriptUsesBackendEntrypoint(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "backend/main.js", "export function start() { return 42; }")
	man := models.ModManifest{}
	if got := resolveScript(man, dir); got != "export function start() { return 42; }" {
		t.Fatalf("default backend entrypoint: got %q", got)
	}
	custom := models.ModManifest{Entrypoints: models.ModEntrypoints{Backend: "server/run.js"}}
	writeTestFile(t, dir, "server/run.js", "custom();")
	if got := resolveScript(custom, dir); got != "custom();" {
		t.Fatalf("custom backend entrypoint: got %q", got)
	}
	for _, p := range []string{"../secret.js", "..", "/etc/passwd"} {
		m := models.ModManifest{Entrypoints: models.ModEntrypoints{Backend: p}}
		if got := resolveScript(m, dir); got != "" {
			t.Errorf("backend entrypoint %q: got %q, want empty", p, got)
		}
	}
}

// TestActivateRecordsScreenSlotProps locks the M15 seam: a manifest-declared
// `mod.screen` slot (with its nav props) must survive the activation snapshot
// verbatim, and the recorded bundle URL must point at the mod's asset route so
// the /mods/view/<slug> route + Sidebar nav can load it. Uses the noop runtime
// (no build tag) — activation must never require the Goja backend.
func TestActivateRecordsScreenSlotProps(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KSPANEL_DB", filepath.Join(dir, "kspanel.db"))
	root := filepath.Join(dir, "mods")
	SetStorageRoot(root)

	modDir := filepath.Join(root, "screen-test")
	writeTestFile(t, modDir, "frontend/bundle.js", "window.KS.registerComponent('mod.screen','Screen',function(){return null;});")
	man := []byte(`{
		"name": "Screen Test",
		"slug": "screen-test",
		"version": "1.2.0",
		"entrypoints": {"frontend": "frontend/bundle.js"},
		"slots": [{
			"name": "mod.screen",
			"component": "Screen",
			"props": {"title": "Hello Screen", "icon": "Mods", "nav": true, "order": 50}
		}]
	}`)

	eng := New()
	if err := eng.Activate(context.Background(), &models.Mod{
		Slug:     "screen-test",
		Version:  "1.2.0",
		Manifest: man,
	}); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	defer eng.Deactivate("screen-test")

	slots := eng.ActiveSlots()
	if len(slots) != 1 {
		t.Fatalf("got %d slots, want 1: %#v", len(slots), slots)
	}
	s := slots[0]
	if s.Name != "mod.screen" || s.Component != "Screen" || s.Mod != "screen-test" {
		t.Fatalf("slot identity mismatch: %#v", s)
	}
	if want := "/api/mods/assets/screen-test/frontend/bundle.js?v=1.2.0"; s.BundleURL != want {
		t.Fatalf("bundle URL = %q, want %q", s.BundleURL, want)
	}

	var props map[string]any
	if err := json.Unmarshal(s.Props, &props); err != nil {
		t.Fatalf("props not valid JSON: %v (%s)", err, string(s.Props))
	}
	if props["title"] != "Hello Screen" || props["icon"] != "Mods" || props["nav"] != true || props["order"] != float64(50) {
		t.Fatalf("mod.screen props did not survive activation: %#v", props)
	}
}
