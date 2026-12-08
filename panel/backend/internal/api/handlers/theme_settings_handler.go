package handlers

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/themeval"
	"github.com/go-chi/chi/v5"
)

// themeSettingsDTO is the PUT body. Values are the user's picks for the
// theme's settings_schema; the server clamps and filters them so a stale
// client cannot inject unknown keys or out-of-range numbers.
type themeSettingsDTO struct {
	Values map[string]any `json:"values"`
}

// resolveThemeSettingsSpec merges settings_schema/settings_defaults through a
// theme's parent chain before validating per-user values. Child themes are
// stored sparse, so their own spec usually has no schema; without this merge
// the server would reject every inherited setting as "unknown" even though
// the Studio (which resolves inheritance client-side) offers the control.
func resolveThemeSettingsSpec(repo *repository.ThemeRepository, theme *models.Theme) json.RawMessage {
	if theme == nil || len(theme.Spec) == 0 {
		return nil
	}
	var own map[string]any
	if err := json.Unmarshal(theme.Spec, &own); err != nil {
		return theme.Spec
	}
	chain := []map[string]any{own}
	seen := map[string]bool{theme.ID: true}
	parentID, _ := own["parent_id"].(string)
	for parentID != "" && len(chain) < themeval.MaxExtendsDepth+2 {
		if seen[parentID] {
			break
		}
		seen[parentID] = true
		parent, err := repo.GetTheme(parentID)
		if err != nil || parent == nil {
			break
		}
		var spec map[string]any
		if json.Unmarshal(parent.Spec, &spec) != nil {
			break
		}
		chain = append(chain, spec)
		parentID, _ = spec["parent_id"].(string)
	}

	byKey := map[string]any{}
	defaults := map[string]any{}
	for i := len(chain) - 1; i >= 0; i-- {
		spec := chain[i]
		if arr, ok := spec["settings_schema"].([]any); ok {
			for _, entry := range arr {
				if def, ok := entry.(map[string]any); ok {
					if key, ok := def["key"].(string); ok && key != "" {
						byKey[key] = def
					}
				}
			}
		}
		if defs, ok := spec["settings_defaults"].(map[string]any); ok {
			for k, v := range defs {
				defaults[k] = v
			}
		}
	}
	mergedSchema := make([]any, 0, len(byKey))
	for _, def := range byKey {
		mergedSchema = append(mergedSchema, def)
	}
	own["settings_schema"] = mergedSchema
	if len(defaults) > 0 {
		own["settings_defaults"] = defaults
	}
	raw, err := json.Marshal(own)
	if err != nil {
		return theme.Spec
	}
	return raw
}

// GetMyThemeSettingsHandler returns every saved per-user settings document
// for the authenticated user. Authentication-gated only (no MANAGE_THEMES):
// these are the caller's own preferences.
func GetMyThemeSettingsHandler(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r)
	if err != nil || uid == 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	repo, closeFn := openThemeRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	settings, err := repo.ListUserThemeSettings(uid)
	if err != nil {
		log.Println("ListUserThemeSettings error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if settings == nil {
		settings = map[string]json.RawMessage{}
	}
	writeJSON(w, map[string]any{"settings": settings})
}

// PutMyThemeSettingsHandler validates and stores the caller's values for one
// global theme. Unknown keys are dropped, numbers clamped, selects checked
// against the theme's CURRENT schema. Returns the sanitized document so the
// client can persist exactly what the server accepted.
func PutMyThemeSettingsHandler(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r)
	if err != nil || uid == 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	themeID := chi.URLParam(r, "themeId")
	if themeID == "" {
		http.Error(w, "themeId is required", http.StatusBadRequest)
		return
	}
	var dto themeSettingsDTO
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if dto.Values == nil {
		dto.Values = map[string]any{}
	}

	repo, closeFn := openThemeRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	theme, terr := repo.GetTheme(themeID)
	if terr != nil || theme == nil {
		http.Error(w, "theme not found", http.StatusNotFound)
		return
	}
	clean, errs, warnings := themeval.ValidateSettings(resolveThemeSettingsSpec(repo, theme), dto.Values)
	if len(errs) > 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{
			"error":    "invalid theme settings",
			"errors":   errs,
			"warnings": warnings,
		})
		return
	}
	raw, merr := json.Marshal(clean)
	if merr != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if err := repo.UpsertUserThemeSettings(uid, themeID, raw); err != nil {
		log.Println("UpsertUserThemeSettings error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if warnings == nil {
		warnings = []string{}
	}
	writeJSON(w, map[string]any{"settings": clean, "warnings": warnings})
}

// DeleteMyThemeSettingsHandler removes the caller's saved values for one
// theme, reverting to defaults defined by the theme itself.
func DeleteMyThemeSettingsHandler(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r)
	if err != nil || uid == 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	themeID := chi.URLParam(r, "themeId")
	if themeID == "" {
		http.Error(w, "themeId is required", http.StatusBadRequest)
		return
	}
	repo, closeFn := openThemeRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	if err := repo.DeleteUserThemeSettings(uid, themeID); err != nil {
		log.Println("DeleteUserThemeSettings error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ValidateThemeHandler validates a prospective theme document WITHOUT
// persisting it, so the Studio can surface errors before save. Returns 200
// even for invalid specs; `valid` is the machine-readable gate.
func ValidateThemeHandler(w http.ResponseWriter, r *http.Request) {
	var dto struct {
		ID   string          `json:"id"`
		Name string          `json:"name"`
		Spec json.RawMessage `json:"spec"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if len(dto.Spec) == 0 || !json.Valid(dto.Spec) {
		http.Error(w, "spec must be valid JSON", http.StatusBadRequest)
		return
	}
	repo, closeFn := openThemeRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	v := validateStoredTheme(repo, dto.ID, dto.Name, dto.Spec)
	writeJSON(w, map[string]any{
		"valid":    v.Valid(),
		"errors":   v.Errors,
		"warnings": v.Warnings,
	})
}
