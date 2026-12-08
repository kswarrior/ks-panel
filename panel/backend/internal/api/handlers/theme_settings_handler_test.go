package handlers

import (
	"encoding/json"
	"testing"

	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/themeval"
)

// TestResolveThemeSettingsSpecInheritsParentSchema proves a sparse global
// child theme can still use settings defined by its parent. Without the merge
// the settings API treats every inherited key as unknown and drops it.
func TestResolveThemeSettingsSpecInheritsParentSchema(t *testing.T) {
	themeUploadTestDB(t)
	con, err := repository.OpenDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer con.Close()
	repo := repository.NewThemeRepository(con)

	parentSpec := json.RawMessage(`{
		"settings_schema": [
			{"key":"glow","label":"Glow","type":"number","default":4,"min":0,"max":10,"css_var":"--ks-glow"},
			{"key":"density","label":"Density","type":"select","default":"cozy","options":[{"label":"Cozy","value":"cozy"},{"label":"Compact","value":"compact"}]}
		],
		"settings_defaults": {"glow": 4}
	}`)
	if _, err := repo.CreateTheme(repository.UpsertThemeInput{
		ID: "parent", Name: "Parent", Spec: parentSpec, CreatedBy: 1,
	}); err != nil {
		t.Fatalf("create parent: %v", err)
	}
	childSpec := json.RawMessage(`{"parent_id":"parent","card":{"background":"#111111"}}`)
	if _, err := repo.CreateTheme(repository.UpsertThemeInput{
		ID: "child", Name: "Child", Spec: childSpec, CreatedBy: 1,
	}); err != nil {
		t.Fatalf("create child: %v", err)
	}

	child, err := repo.GetTheme("child")
	if err != nil || child == nil {
		t.Fatalf("get child: %v", err)
	}
	// The raw sparse spec has no schema, so the old code rejected inherited keys.
	if _, errs, _ := themeval.ValidateSettings(child.Spec, map[string]any{"glow": float64(7)}); len(errs) != 0 {
		// Validation itself only warns for unknown keys; prove the resolved
		// spec returns a value rather than silently dropping it.
		t.Logf("raw sparse spec errors (expected none): %v", errs)
	}
	merged := resolveThemeSettingsSpec(repo, child)
	clean, errs, _ := themeval.ValidateSettings(merged, map[string]any{
		"glow": float64(7), "density": "compact",
	})
	if len(errs) != 0 {
		t.Fatalf("inherited settings rejected: %v (spec %s)", errs, merged)
	}
	if clean["glow"] != float64(7) || clean["density"] != "compact" {
		t.Fatalf("clean settings lost inherited values: %#v", clean)
	}

	// The child's own sparse fields survive the merge.
	var spec map[string]any
	if err := json.Unmarshal(merged, &spec); err != nil {
		t.Fatalf("merged spec invalid: %v", err)
	}
	if card, _ := spec["card"].(map[string]any); card["background"] != "#111111" {
		t.Fatalf("merged spec lost child fields: %s", merged)
	}
}
