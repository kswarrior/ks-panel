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

// Common service errors
var (
	ErrInvalidID       = errors.New("invalid ID")
	ErrNameRequired    = errors.New("name is required")
	ErrKindRequired    = errors.New("kind is required")
	ErrSpecRequired    = errors.New("spec is required")
	ErrNotFound        = errors.New("not found")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrForbidden       = errors.New("forbidden")
	ErrInternalError   = errors.New("internal server error")
)

// HTTPError represents an error with an HTTP status code.
type HTTPError struct {
	Code    int
	Message string
	Err     error
}

func (e *HTTPError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

// NewHTTPError creates a new HTTP error.
func NewHTTPError(code int, message string, err error) *HTTPError {
	return &HTTPError{Code: code, Message: message, Err: err}
}

// IsNotFound checks if the error is a not found error.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, sql.ErrNoRows)
}

// ToHTTPError converts an error to an HTTP error with appropriate status code.
func ToHTTPError(err error) *HTTPError {
	if err == nil {
		return nil
	}

	switch {
	case IsNotFound(err):
		return NewHTTPError(http.StatusNotFound, "not found", err)
	case errors.Is(err, ErrInvalidID), errors.Is(err, ErrNameRequired), errors.Is(err, ErrKindRequired), errors.Is(err, ErrSpecRequired):
		return NewHTTPError(http.StatusBadRequest, "bad request", err)
	case errors.Is(err, ErrUnauthorized):
		return NewHTTPError(http.StatusUnauthorized, "unauthorized", err)
	case errors.Is(err, ErrForbidden):
		return NewHTTPError(http.StatusForbidden, "forbidden", err)
	default:
		return NewHTTPError(http.StatusInternalServerError, "internal server error", err)
	}
}