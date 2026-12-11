package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/example/kspanel/internal/repository"
)

// BaseService provides common functionality for all services.
type BaseService struct {
	db *sql.DB
}

// NewBaseService creates a new base service with the given database connection.
func NewBaseService(db *sql.DB) *BaseService {
	return &BaseService{db: db}
}

// DB returns the underlying database connection.
func (s *BaseService) DB() *sql.DB {
	return s.db
}

// WithTx executes fn within a database transaction.
// If fn returns an error, the transaction is rolled back.
// Otherwise, it is committed.
func (s *BaseService) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()

	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return rbErr
		}
		return err
	}

	return tx.Commit()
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