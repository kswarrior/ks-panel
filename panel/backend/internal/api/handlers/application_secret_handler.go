package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/example/kspanel/internal/appspec"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/secretbox"
	"github.com/go-chi/chi/v5"
)

// Catalog-level application secrets. Values are AES-256-GCM sealed before
// they touch the database and are only opened inside the run/start paths;
// list responses expose key names and timestamps, never plaintext or masks.

func loadSecretApp(w http.ResponseWriter, r *http.Request) (*repository.ApplicationRepository, *models.Application, func(), bool) {
	appID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return nil, nil, func() {}, false
	}
	repo, closeFn := openAppRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return nil, nil, func() {}, false
	}
	app, err := repo.GetApplication(appID)
	if err != nil {
		closeFn()
		http.Error(w, "application not found", http.StatusNotFound)
		return nil, nil, func() {}, false
	}
	if err := loadAppAccess(r).checkApp(app); err != nil {
		closeFn()
		writeAppAccessError(w, err)
		return nil, nil, func() {}, false
	}
	return repo, app, closeFn, true
}

// ListApplicationSecretsHandler serves GET /api/applications/{id}/secrets.
func ListApplicationSecretsHandler(w http.ResponseWriter, r *http.Request) {
	repo, app, closeFn, ok := loadSecretApp(w, r)
	if !ok {
		return
	}
	defer closeFn()
	items, err := repository.NewApplicationSecretRepository(repo.DB()).ListApplicationSecrets(app.ID)
	if err != nil {
		log.Println("ListApplicationSecrets error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, items)
}

// SetApplicationSecretsHandler serves PUT /api/applications/{id}/secrets with
// {"secrets": {"KEY": "value"}}. The map is replaced: keys omitted from the
// request are deleted. Values are sealed individually.
func SetApplicationSecretsHandler(w http.ResponseWriter, r *http.Request) {
	repo, app, closeFn, ok := loadSecretApp(w, r)
	if !ok {
		return
	}
	defer closeFn()
	var dto struct {
		Secrets map[string]string `json:"secrets"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	clean, err := appspec.ValidateEnv(dto.Secrets)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	secretRepo := repository.NewApplicationSecretRepository(repo.DB())
	existing, err := secretRepo.ListApplicationSecrets(app.ID)
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	for _, old := range existing {
		if _, keep := clean[old.Key]; !keep {
			if err := secretRepo.DeleteApplicationSecret(app.ID, old.Key); err != nil {
				http.Error(w, "server error", http.StatusInternalServerError)
				return
			}
		}
	}
	keys := make([]string, 0, len(clean))
	for key, value := range clean {
		raw, serr := secretbox.Seal([]byte(value))
		if serr != nil {
			log.Println("secret seal error:", serr)
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		if err := secretRepo.SetApplicationSecret(app.ID, key, base64.StdEncoding.EncodeToString(raw)); err != nil {
			log.Println("SetApplicationSecret error:", err)
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		keys = append(keys, key)
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "secrets",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("updated %d catalog secret(s) for application %q", len(keys), app.Name),
	})
	items, _ := secretRepo.ListApplicationSecrets(app.ID)
	writeJSON(w, items)
}

// DeleteApplicationSecretHandler serves
// DELETE /api/applications/{id}/secrets/{key}.
func DeleteApplicationSecretHandler(w http.ResponseWriter, r *http.Request) {
	repo, app, closeFn, ok := loadSecretApp(w, r)
	if !ok {
		return
	}
	defer closeFn()
	key := chi.URLParam(r, "key")
	if !appspec.IsEnvName(key) {
		http.Error(w, "invalid secret key", http.StatusBadRequest)
		return
	}
	if err := repository.NewApplicationSecretRepository(repo.DB()).DeleteApplicationSecret(app.ID, key); err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "secrets",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("deleted catalog secret %q for application %q", key, app.Name),
	})
	w.WriteHeader(http.StatusNoContent)
}
