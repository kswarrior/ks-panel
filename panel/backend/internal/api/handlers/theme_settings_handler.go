package handlers

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/example/kspanel/internal/themeval"
	"github.com/go-chi/chi/v5"
)

// themeSettingsDTO is the PUT body. Values are the user's picks for the
// theme's settings_schema; the server clamps and filters them so a stale
// client cannot inject unknown keys or out-of-range numbers.
type themeSettingsDTO struct {
	Values map[string]any `json:"values"`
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
	clean, errs, warnings := themeval.ValidateSettings(theme.Spec, dto.Values)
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
