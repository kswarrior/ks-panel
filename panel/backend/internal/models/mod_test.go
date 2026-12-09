package models

import (
	"strings"
	"testing"
)

func TestEffectiveEntrypoints(t *testing.T) {
	if got := (ModManifest{}).EffectiveUIBundlePath(); got != DefaultUIBundlePath {
		t.Fatalf("default frontend: got %q, want %q", got, DefaultUIBundlePath)
	}
	if got := (ModManifest{Entrypoints: ModEntrypoints{Frontend: "  ui/main.js  "}}).EffectiveUIBundlePath(); got != "ui/main.js" {
		t.Fatalf("custom frontend: got %q, want %q", got, "ui/main.js")
	}
	if got := (ModManifest{}).EffectiveBackendScript(); got != DefaultBackendScriptPath {
		t.Fatalf("default backend: got %q, want %q", got, DefaultBackendScriptPath)
	}
	if got := (ModManifest{Entrypoints: ModEntrypoints{Backend: " main.js "}}).EffectiveBackendScript(); got != "main.js" {
		t.Fatalf("custom backend: got %q, want %q", got, "main.js")
	}
}

func TestValidateEntrypoints(t *testing.T) {
	valid := []ModManifest{
		{},
		{Entrypoints: ModEntrypoints{Frontend: "frontend/bundle.js"}},
		{Entrypoints: ModEntrypoints{Backend: "backend/main.js", Frontend: "ui/nested/main.js"}},
	}
	for _, m := range valid {
		if err := ValidateEntrypoints(m); err != nil {
			t.Errorf("ValidateEntrypoints(%+v) = %v, want nil", m, err)
		}
	}

	invalid := []ModManifest{
		{Entrypoints: ModEntrypoints{Frontend: "../evil.js"}},
		{Entrypoints: ModEntrypoints{Backend: ".."}},
		{Entrypoints: ModEntrypoints{Frontend: "/etc/passwd"}},
		{Entrypoints: ModEntrypoints{Backend: "a/../../b.js"}},
		{Entrypoints: ModEntrypoints{Frontend: "a/./b.js"}},
		{Entrypoints: ModEntrypoints{Backend: `a\b.js`}},
		{Entrypoints: ModEntrypoints{Frontend: "a\x00b.js"}},
		{Entrypoints: ModEntrypoints{Frontend: strings.Repeat("a", 257)}},
		{Entrypoints: ModEntrypoints{Frontend: ".data/main.js"}},
		{Entrypoints: ModEntrypoints{Backend: ".system/main.js"}},
	}
	for _, m := range invalid {
		if err := ValidateEntrypoints(m); err == nil {
			t.Errorf("ValidateEntrypoints(%+v) = nil, want error", m)
		}
	}
}

// TestValidateSettings covers the settings-schema gate: key shape +
// uniqueness, type vocabulary, select options, defaults vs their own type and
// the count cap. A schema that passes here is what the settings API + the
// ks.settings binding enforce writes against.
func TestValidateSettings(t *testing.T) {
	valid := []ModManifest{
		{},
		{Settings: []ModSettingDefinition{
			{Key: "api_key", Type: "password", Label: "API key"},
			{Key: "region", Type: "select", Options: []string{"eu", "us"}, Default: "eu"},
			{Key: "retries", Type: "number", Default: "3"},
			{Key: "enabled", Type: "toggle", Default: "true"},
			{Key: "greeting", Type: "text"},
		}},
	}
	for _, m := range valid {
		if err := ValidateSettings(m); err != nil {
			t.Errorf("ValidateSettings(%+v) = %v, want nil", m.Settings, err)
		}
	}

	invalid := []struct {
		name string
		def  ModSettingDefinition
	}{
		{"uppercase key", ModSettingDefinition{Key: "API_KEY", Type: "text"}},
		{"dash in key", ModSettingDefinition{Key: "api-key", Type: "text"}},
		{"empty key", ModSettingDefinition{Key: "", Type: "text"}},
		{"key too long", ModSettingDefinition{Key: strings.Repeat("a", 65), Type: "text"}},
		{"unknown type", ModSettingDefinition{Key: "k", Type: "date"}},
		{"select without options", ModSettingDefinition{Key: "k", Type: "select"}},
		{"select empty option", ModSettingDefinition{Key: "k", Type: "select", Options: []string{""}}},
		{"select duplicate option", ModSettingDefinition{Key: "k", Type: "select", Options: []string{"a", "a"}}},
		{"options on text", ModSettingDefinition{Key: "k", Type: "text", Options: []string{"a"}}},
		{"bad number default", ModSettingDefinition{Key: "k", Type: "number", Default: "abc"}},
		{"bad toggle default", ModSettingDefinition{Key: "k", Type: "toggle", Default: "yes"}},
		{"select default not in options", ModSettingDefinition{Key: "k", Type: "select", Options: []string{"a"}, Default: "b"}},
		{"password default", ModSettingDefinition{Key: "k", Type: "password", Default: "hunter2"}},
		{"label too long", ModSettingDefinition{Key: "k", Type: "text", Label: strings.Repeat("l", 129)}},
		{"description too long", ModSettingDefinition{Key: "k", Type: "text", Description: strings.Repeat("d", 513)}},
	}
	for _, tc := range invalid {
		if err := ValidateSettings(ModManifest{Settings: []ModSettingDefinition{tc.def}}); err == nil {
			t.Errorf("%s: expected rejection for %+v", tc.name, tc.def)
		}
	}

	if err := ValidateSettings(ModManifest{Settings: []ModSettingDefinition{
		{Key: "dup", Type: "text"}, {Key: "dup", Type: "text"},
	}}); err == nil {
		t.Error("duplicate keys: expected rejection")
	}

	tooMany := make([]ModSettingDefinition, MaxSettingsPerMod+1)
	for i := range tooMany {
		tooMany[i] = ModSettingDefinition{Key: "k" + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26)), Type: "text"}
	}
	if err := ValidateSettings(ModManifest{Settings: tooMany}); err == nil {
		t.Errorf("expected rejection above the %d-setting cap", MaxSettingsPerMod)
	}
}

// TestValidateSettingValue covers per-value type checks shared by the PUT
// endpoint and the sandbox binding.
func TestValidateSettingValue(t *testing.T) {
	sel := ModSettingDefinition{Key: "s", Type: "select", Options: []string{"eu", "us"}}
	cases := []struct {
		def   ModSettingDefinition
		value string
		ok    bool
	}{
		{ModSettingDefinition{Type: "text"}, "anything at all", true},
		{ModSettingDefinition{Type: "password"}, "s3cret!", true},
		{ModSettingDefinition{Type: "number"}, "3.5", true},
		{ModSettingDefinition{Type: "number"}, "-2", true},
		{ModSettingDefinition{Type: "number"}, "abc", false},
		{ModSettingDefinition{Type: "toggle"}, "true", true},
		{ModSettingDefinition{Type: "toggle"}, "false", true},
		{ModSettingDefinition{Type: "toggle"}, "1", false},
		{sel, "eu", true},
		{sel, "apac", false},
		{ModSettingDefinition{Type: "text"}, strings.Repeat("x", MaxModSettingValueBytes+1), false},
	}
	for _, tc := range cases {
		err := ValidateSettingValue(tc.def, tc.value)
		if (err == nil) != tc.ok {
			t.Errorf("ValidateSettingValue(%+v, %q) = %v, want ok=%v", tc.def, tc.value, err, tc.ok)
		}
	}
}
