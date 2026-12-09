package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/example/kspanel/internal/modengine"
	"github.com/example/kspanel/internal/repository"
)

type modStorageDTO struct {
	Path         string `json:"path"`
	Migrate      bool   `json:"migrate"`
	ValidateOnly bool   `json:"validate_only"`
}

type modStorageResponse struct {
	Path      string `json:"path"`
	Default   string `json:"default_path"`
	Mods      int    `json:"mods"`
	Bytes     int64  `json:"bytes"`
	Writable  bool   `json:"writable"`
	IsDefault bool   `json:"is_default"`
}

// ModStorageHandler serves GET /api/mods/storage. The response reports the
// active root, the default root, and aggregate usage so the settings UI can
// render the directory picker.
func ModStorageHandler(w http.ResponseWriter, r *http.Request) {
	info, err := modengine.Info()
	if err != nil && !info.Available {
		log.Printf("ModStorage: inspect root: %v", err)
	}
	def, _ := modengine.DefaultStorageRoot()
	writeJSON(w, modStorageResponse{
		Path:      info.Path,
		Default:   def,
		Mods:      info.Mods,
		Bytes:     info.Bytes,
		Writable:  info.Writable,
		IsDefault: info.Default,
	})
}

// SetModStorageHandler serves PUT /api/mods/storage. It validates the new path
// (absolute, writable) and, when installed mods exist, requires migrate=true to
// copy them across. The old root is never deleted automatically.
func SetModStorageHandler(w http.ResponseWriter, r *http.Request) {
	var dto modStorageDTO
	if err := json.NewDecoder(r.Body).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	repo, closeFn := openModRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	if dto.ValidateOnly {
		if err := modengine.ValidateStoragePath(dto.Path); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		def, _ := modengine.DefaultStorageRoot()
		writeJSON(w, map[string]any{
			"path":         dto.Path,
			"default_path": def,
			"valid":        true,
		})
		return
	}
	moved, err := modengine.RelocateStorage(repo, dto.Path, dto.Migrate)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			http.Error(w, "storage path is not writable", http.StatusForbidden)
			return
		}
		log.Printf("ModStorage: relocate to %q: %v", dto.Path, err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	info, ierr := modengine.Info()
	if ierr != nil && !info.Available {
		log.Printf("ModStorage: inspect new root: %v", ierr)
	}
	def, _ := modengine.DefaultStorageRoot()
	RecordActivity(r, repository.ActivityInput{
		Category: "mod",
		Action:   "storage",
		TargetID: nil,
		Message:  fmt.Sprintf("moved mod storage to %s (%d mod(s) migrated)", dto.Path, moved),
	})
	writeJSON(w, modStorageResponse{
		Path:      info.Path,
		Default:   def,
		Mods:      info.Mods,
		Bytes:     info.Bytes,
		Writable:  info.Writable,
		IsDefault: info.Default,
	})
}
