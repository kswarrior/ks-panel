package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/specyaml"
)

// TemplateService handles business logic for template operations.
type TemplateService struct {
	*BaseService
}

// NewTemplateService creates a new template service.
func NewTemplateService(db *sql.DB) *TemplateService {
	return &TemplateService{BaseService: NewBaseService(db)}
}

// ListTemplates returns all templates visible to the user based on their permissions.
func (s *TemplateService) ListTemplates(ctx context.Context, userID int64, hasAll, hasOwn bool) ([]models.Template, error) {
	repo := repository.NewTemplateRepository(s.DB())
	if hasAll {
		return repo.List()
	}
	if hasOwn && userID != 0 {
		return repo.ListByOwner(userID)
	}
	// Legacy behavior: if no scope keys, show all (for backward compatibility)
	return repo.List()
}

// GetTemplate returns a single template by ID.
func (s *TemplateService) GetTemplate(ctx context.Context, id int64) (*models.Template, error) {
	if id <= 0 {
		return nil, ErrInvalidID
	}
	repo := repository.NewTemplateRepository(s.DB())
	return repo.Get(id)
}

// CreateTemplate creates a new template after validation.
func (s *TemplateService) CreateTemplate(ctx context.Context, input repository.TemplateInput) (int64, error) {
	if err := s.validateTemplateInput(input); err != nil {
		return 0, err
	}

	var id int64
	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		repo := repository.NewTemplateRepository(tx)
		var err error
		id, err = repo.Create(input)
		return err
	})

	return id, err
}

// UpdateTemplate updates an existing template after validation.
func (s *TemplateService) UpdateTemplate(ctx context.Context, id int64, input repository.TemplateInput) error {
	if id <= 0 {
		return ErrInvalidID
	}
	if err := s.validateTemplateInput(input); err != nil {
		return err
	}

	return s.WithTx(ctx, func(tx *sql.Tx) error {
		repo := repository.NewTemplateRepository(tx)
		return repo.Update(id, input)
	})
}

// DeleteTemplate deletes a template.
func (s *TemplateService) DeleteTemplate(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalidID
	}

	return s.WithTx(ctx, func(tx *sql.Tx) error {
		repo := repository.NewTemplateRepository(tx)
		return repo.Delete(id)
	})
}

// validateTemplateInput validates the template input.
func (s *TemplateService) validateTemplateInput(input repository.TemplateInput) error {
	if strings.TrimSpace(input.Name) == "" {
		return ErrNameRequired
	}
	if strings.TrimSpace(input.Kind) == "" {
		return ErrKindRequired
	}
	if !isValidKind(input.Kind) {
		return fmt.Errorf("invalid kind: %s", input.Kind)
	}
	if strings.TrimSpace(input.Spec) == "" {
		return ErrSpecRequired
	}
	// Validate spec is valid YAML
	if err := specyaml.ValidateYAML(input.Spec); err != nil {
		return fmt.Errorf("invalid spec YAML: %w", err)
	}
	return nil
}

// isValidKind checks if the kind is a valid driver type.
func isValidKind(kind string) bool {
	validKinds := map[string]bool{
		"docker":    true,
		"lxd":       true,
		"kvm":       true,
		"multipass": true,
		"host":      true,
	}
	return validKinds[strings.ToLower(kind)]
}