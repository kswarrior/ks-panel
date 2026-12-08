package themeval

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func baseSpec() map[string]any {
	return map[string]any{
		"id":   "aurora",
		"name": "Aurora",
		"background": map[string]any{
			"type": "color", "color": "#0b1120", "image_url": "", "video_url": "",
		},
		"card":       map[string]any{"background": "rgba(15,23,42,0.6)", "text_color": "#e2e8f0"},
		"typography": map[string]any{"body_color": "#e2e8f0", "heading_color": "#ffffff"},
		"customCSS":  map[string]any{"global": ".ks-card { border-color: #334155; }", "scopes": map[string]any{}},
	}
}

func rawSpec(t *testing.T, spec map[string]any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func hasErrorContaining(v *Validation, want string) bool {
	for _, e := range v.Errors {
		if strings.Contains(e, want) {
			return true
		}
	}
	return false
}

func TestValidateSpecAcceptsSparseTheme(t *testing.T) {
	v := ValidateSpec(rawSpec(t, baseSpec()))
	if !v.Valid() {
		t.Fatalf("expected valid, got errors: %v", v.Errors)
	}
}

func TestValidateSpecRejectsUnsafeURLAndCSS(t *testing.T) {
	spec := baseSpec()
	spec["background"].(map[string]any)["image_url"] = "javascript:alert(1)"
	spec["customCSS"].(map[string]any)["global"] = "</style><script>alert(1)</script>"
	v := ValidateSpec(rawSpec(t, spec))
	if !hasErrorContaining(v, "unsafe or unsupported URL") {
		t.Fatalf("expected URL error, got %v", v.Errors)
	}
	if !hasErrorContaining(v, "</style") {
		t.Fatalf("expected CSS breakout error, got %v", v.Errors)
	}
}

func TestValidateSpecSchemesAndSettings(t *testing.T) {
	spec := baseSpec()
	spec["schemes"] = map[string]any{
		"light": map[string]any{"background": map[string]any{"color": "#ffffff"}},
		"sepia": map[string]any{},
	}
	spec["settings_schema"] = []any{
		map[string]any{"key": "density", "type": "select", "default": "cozy", "options": []any{
			map[string]any{"label": "Cozy", "value": "cozy"},
			map[string]any{"label": "Compact", "value": "compact"},
		}, "css_var": "--ks-density"},
		map[string]any{"key": "glow", "type": "number", "default": 4, "min": 0, "max": 10},
		map[string]any{"key": "glow", "type": "boolean", "default": true},
	}
	v := ValidateSpec(rawSpec(t, spec))
	if !hasErrorContaining(v, "only light/dark") {
		t.Fatalf("expected scheme error, got %v", v.Errors)
	}
	if !hasErrorContaining(v, `duplicate setting key "glow"`) {
		t.Fatalf("expected duplicate setting error, got %v", v.Errors)
	}
}

func TestValidateInheritanceCycle(t *testing.T) {
	parent := rawSpec(t, map[string]any{"id": "a", "parent_id": "b"})
	child := rawSpec(t, map[string]any{"id": "b", "parent_id": "a"})
	known := map[string]json.RawMessage{"a": parent, "b": child}
	v := ValidateTheme("b", "B", child, "1.0.408", known)
	if !hasErrorContaining(v, "inheritance cycle") {
		t.Fatalf("expected cycle error, got %v", v.Errors)
	}
}

func TestValidateInheritanceMissingParentIsWarning(t *testing.T) {
	raw := rawSpec(t, map[string]any{"id": "child", "parent_id": "missing"})
	v := ValidateTheme("child", "Child", raw, "1.0.408", nil)
	if !v.Valid() {
		t.Fatalf("missing parent must not be fatal: %v", v.Errors)
	}
	if len(v.Warnings) == 0 {
		t.Fatal("expected a missing-parent warning")
	}
}

func TestValidateCompatibility(t *testing.T) {
	spec := baseSpec()
	spec["compatibility"] = map[string]any{"min_panel_version": "9.0.0"}
	v := ValidateTheme("aurora", "Aurora", rawSpec(t, spec), "1.0.408", nil)
	if !hasErrorContaining(v, "requires panel") {
		t.Fatalf("expected compatibility error, got %v", v.Errors)
	}
}

func TestValidateSettings(t *testing.T) {
	spec := baseSpec()
	spec["settings_schema"] = []any{
		map[string]any{"key": "glow", "type": "number", "default": 4, "min": 0, "max": 10},
		map[string]any{"key": "density", "type": "select", "default": "cozy", "options": []any{
			map[string]any{"label": "Cozy", "value": "cozy"},
		}},
	}
	out, errs, warns := ValidateSettings(rawSpec(t, spec), map[string]any{
		"glow": 99, "density": "wide", "stale": true,
	})
	if len(errs) == 0 {
		t.Fatal("expected invalid select error")
	}
	if len(warns) == 0 {
		t.Fatal("expected unknown-key warning")
	}
	if out["glow"] != float64(10) {
		t.Fatalf("expected glow clamped to 10, got %v", out["glow"])
	}
}

func zipPackage(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParsePackageRootManifest(t *testing.T) {
	manifest := `{"id":"zip-theme","name":"Zip","spec":{}}`
	raw, err := ParsePackage(zipPackage(t, map[string]string{
		"theme.json":  manifest,
		"preview.png": "not-an-image",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != manifest {
		t.Fatalf("unexpected manifest: %s", raw)
	}
}

func TestParsePackageNestedManifest(t *testing.T) {
	manifest := `{"id":"zip-theme","name":"Zip"}`
	for _, name := range []string{"my-theme/theme.toml", "my-theme/manifest.json"} {
		raw, err := ParsePackage(zipPackage(t, map[string]string{name: manifest}))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(raw) != manifest {
			t.Fatalf("%s: unexpected manifest: %s", name, raw)
		}
	}
}

func TestParsePackageRejectsTraversalAndDuplicates(t *testing.T) {
	if _, err := ParsePackage(zipPackage(t, map[string]string{
		"../theme.json": `{"id":"x","name":"X"}`,
	})); err == nil || !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("expected traversal rejection, got %v", err)
	}
	if _, err := ParsePackage(zipPackage(t, map[string]string{
		"theme.json":    `{"id":"a","name":"A"}`,
		"manifest.toml": `id = "b"`,
	})); err == nil {
		t.Fatal("expected duplicate top-level manifest rejection")
	}
}
