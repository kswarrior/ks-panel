package models

import (
	"errors"
	"strings"
	"testing"
)

func manifestOpts() ManifestValidationOptions {
	return ManifestValidationOptions{
		PanelVersion:    "1.2.3",
		EngineVersion:   CurrentEngineVersion,
		SDKVersion:      CurrentSDKVersion,
		RequireIdentity: true,
	}
}

func TestValidateManifestUnified(t *testing.T) {
	base := []byte(`{"name":"Unified","slug":"unified","version":"1.0.0",` +
		`"description":"one format","author":"Acme",` +
		`"entrypoints":{"frontend":"frontend/bundle.js","backend":"backend/main.js"},` +
		`"settings":[{"key":"enabled","type":"toggle"}],` +
		`"slots":[{"name":"dashboard.cards","component":"Card"}],` +
		`"hooks":[{"event":"post:instance.start","phase":"post","handler":"onStart"}],` +
		`"schedules":[{"name":"hourly_sync","cron":"0 * * * *","handler":"sync","timezone":"UTC"}],` +
		`"permissionsDeclared":[{"key":"audit"}],` +
		`"provides":["slot:new"],"publisher":"Acme","tags":["tools"]}`)
	if _, err := ValidateManifest(base, manifestOpts()); err != nil {
		t.Fatalf("unified manifest rejected: %v", err)
	}

	minimal := []byte(`{"name":"Minimal","slug":"minimal","version":"1.0.0"}`)
	if _, err := ValidateManifest(minimal, manifestOpts()); err != nil {
		t.Fatalf("minimal manifest rejected: %v", err)
	}
}

func TestValidateManifestRejectsGenerationSchemas(t *testing.T) {
	for _, field := range []string{
		`"apiVersion":3`,
		`"engineVersion":2`,
		`"backendScript":"x.js"`,
		`"backendScriptSource":"var x = 1;"`,
		`"uiBundle":"ui/main.js"`,
		`"uiBundleSource":"var x = 1;"`,
	} {
		raw := []byte(`{"name":"Old","slug":"old","version":"1.0.0",` + field + `}`)
		if _, err := ValidateManifest(raw, manifestOpts()); err == nil {
			t.Errorf("generation field %s was accepted", field)
		}
	}
}

func TestValidateManifestDependencies(t *testing.T) {
	base := `"name":"Dep","slug":"dep","version":"1.0.0"`
	valid := []string{
		`{` + base + `,"requires":{"other":"^1.2.3"}}`,
		`{` + base + `,"requires":{"mods":{"other":">=1.0.0"},"panel":">=1.0.0","engine":">=2","sdk":"*"}}`,
		`{` + base + `,"requires":{}}`,
	}
	for _, raw := range valid {
		if _, err := ValidateManifest([]byte(raw), manifestOpts()); err != nil {
			t.Errorf("valid requires rejected: %v (%s)", err, raw)
		}
	}
	invalid := []string{
		`{` + base + `,"requires":{"dep":"*"}}`,
		`{` + base + `,"requires":{"BAD SLUG":"*"}}`,
		`{` + base + `,"requires":{"other":"nope"}}`,
		`{` + base + `,"requires":{"other":123}}`,
		`{` + base + `,"requires":{"mods":{"other":"*"},"typo":"*"}}`,
	}
	for _, raw := range invalid {
		if _, err := ValidateManifest([]byte(raw), manifestOpts()); err == nil {
			t.Errorf("invalid requires accepted: %s", raw)
		}
	}
}

func TestValidateManifestCompatibility(t *testing.T) {
	base := `{"name":"Compat","slug":"compat","version":"1.0.0"`
	if _, err := ValidateManifest([]byte(base+`,"requires":{"panel":">=1.0.0"}}`), manifestOpts()); err != nil {
		t.Fatalf("compatible panel rejected: %v", err)
	}
	_, err := ValidateManifest([]byte(base+`,"requires":{"panel":">=9.0.0"}}`), manifestOpts())
	var incompat *IncompatibilityError
	if !errors.As(err, &incompat) || incompat.Component != "panel" {
		t.Fatalf("expected panel incompatibility, got %v", err)
	}
	_, err = ValidateManifest([]byte(base+`,"requires":{"engine":">=3"}}`), manifestOpts())
	if !errors.As(err, &incompat) || incompat.Component != "engine" {
		t.Fatalf("expected engine incompatibility, got %v", err)
	}
	_, err = ValidateManifest([]byte(base+`,"requires":{"sdk":">=2"}}`), manifestOpts())
	if !errors.As(err, &incompat) || incompat.Component != "sdk" {
		t.Fatalf("expected sdk incompatibility, got %v", err)
	}
}

func TestValidateManifestProvidesConflicts(t *testing.T) {
	base := `{"name":"Owner","slug":"owner","version":"1.0.0"`
	valid := []string{
		base + `,"provides":["slot:instance.detail.tabs","component:widget","page:/reports"]}`,
		base + `,"conflicts":["other-mod","slot:other"]}`,
	}
	for _, raw := range valid {
		if _, err := ValidateManifest([]byte(raw), manifestOpts()); err != nil {
			t.Errorf("valid ownership rejected: %v (%s)", err, raw)
		}
	}
	invalid := []string{
		base + `,"provides":["slot:one","slot:one"]}`,
		base + `,"provides":["UPPER"]}`,
		base + `,"conflicts":["owner"]}`,
		base + `,"provides":["slot:one"],"conflicts":["slot:one"]}`,
		base + `,"conflicts":["slot:one","slot:one"]}`,
	}
	for _, raw := range invalid {
		if _, err := ValidateManifest([]byte(raw), manifestOpts()); err == nil {
			t.Errorf("invalid ownership accepted: %s", raw)
		}
	}
}

func TestValidateManifestLimits(t *testing.T) {
	base := `"name":"Limits","slug":"limits","version":"1.0.0"`
	many := func(n int) string { return strings.Repeat(`"x",`, n) + `"x"` }
	cases := []struct {
		name  string
		extra string
		want  string
	}{
		{"slots", `,"slots":[` + strings.TrimSuffix(strings.Repeat(`{"name":"s","component":"c"},`, MaxManifestSlots+1), ",") + `]`, "too many slots"},
		{"hooks", `,"hooks":[` + strings.TrimSuffix(strings.Repeat(`{"event":"e","handler":"h"},`, MaxManifestHooks+1), ",") + `]`, "too many hooks"},
		{"provides", `,"provides":[` + many(MaxModProvides+1) + `]`, "too many provides"},
		{"conflicts", `,"conflicts":[` + many(MaxModConflicts+1) + `]`, "too many conflicts"},
		{"tags", `,"tags":[` + many(MaxModTags+1) + `]`, "too many tags"},
	}
	for _, tc := range cases {
		raw := []byte(`{` + base + tc.extra + `}`)
		if _, err := ValidateManifest(raw, manifestOpts()); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestModRequiresUnmarshalBothForms(t *testing.T) {
	var flat ModRequires
	if err := flat.UnmarshalJSON([]byte(`{"a":"^1.0.0","b":"*"}`)); err != nil {
		t.Fatalf("flat form: %v", err)
	}
	if flat.Mods["a"] != "^1.0.0" || flat.Mods["b"] != "*" {
		t.Fatalf("flat form parsed wrong: %+v", flat)
	}
	var structured ModRequires
	if err := structured.UnmarshalJSON([]byte(`{"mods":{"a":">=1"},"panel":">=1.1","engine":">=2","sdk":"*"}`)); err != nil {
		t.Fatalf("structured form: %v", err)
	}
	if structured.Mods["a"] != ">=1" || structured.Panel != ">=1.1" || structured.Engine != ">=2" || structured.SDK != "*" {
		t.Fatalf("structured form parsed wrong: %+v", structured)
	}
	if err := structured.UnmarshalJSON([]byte(`{"unknown":"*"}`)); err != nil {
		// Unknown keys in the flat form are dependency slugs, not an error.
		t.Fatalf("flat unknown key: %v", err)
	}
	if err := structured.UnmarshalJSON([]byte(`{"mods":{},"typo":"*"}`)); err == nil {
		t.Fatal("structured unknown key should be rejected")
	}
}
