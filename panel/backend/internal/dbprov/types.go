// Package dbprov implements the engine-specific database provisioning
// adapters (MySQL/MariaDB, PostgreSQL, MongoDB, Redis) used by the instance
// Databases page and the administrator database-host manager.
//
// Everything here talks to a database server configured by an administrator.
// Instance users never supply administrative connection targets: the panel
// only dials hosts stored in database_hosts with credentials sealed in the
// panel vault.
package dbprov

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Host is the resolved connection configuration for one managed database
// host. AdminPassword is decrypted only for the duration of one operation.
type Host struct {
	ID            int64
	Name          string
	Engine        string
	Address       string
	Port          int
	PublicAddress string
	PublicPort    int
	AdminUsername string
	AdminPassword string
	TLS           bool
	Options       string
}

// Resource identifies the remote object created for one allocation.
// Name is the database name (or Redis key prefix); Username is the login
// created for the instance; Password is the plaintext used for this single
// provisioning/rotation operation.
type Resource struct {
	Name     string
	Username string
	Password string
}

// Engine is the per-database-engine adapter contract. Operations must be
// idempotent where the engine allows it so a retry after partial failure can
// converge instead of creating duplicates.
type Engine interface {
	Name() string
	Aliases() []string
	DefaultPort() int
	MaxDatabaseNameLen() int
	MaxUsernameLen() int
	ValidateDatabaseName(name string) error
	ValidateUsername(name string) error
	ValidatePassword(password string) error
	GeneratePassword() (string, error)

	// Test validates the administrative connection and returns the server
	// version string.
	Test(ctx context.Context, host Host) (version string, err error)

	// Provision creates the remote database and login, grants least-privilege
	// access and ensures the supplied password is active. It is safe to call
	// again for the same Resource (retry / recovery).
	Provision(ctx context.Context, host Host, res Resource) error

	// RotatePassword changes the login password on the real server.
	RotatePassword(ctx context.Context, host Host, res Resource) error

	// Drop removes the login and the remote database (or Redis ACL user).
	Drop(ctx context.Context, host Host, res Resource) error

	// TestCredentials verifies the allocated login can reach its database.
	TestCredentials(ctx context.Context, host Host, res Resource) error

	// ConnectionURI renders an engine-appropriate URI including credentials.
	// Callers must only return it through an authorized export/reveal path.
	ConnectionURI(host Host, res Resource) string

	// BackupMode names the CLI tool family used for logical backups
	// ("mysqldump", "pg_dump", or "" when unsupported).
	BackupMode() string
}

// ErrUnsupported is returned when an engine cannot perform the requested
// operation (for example credentials of an externally managed allocation
// cannot be rotated by the panel).
var ErrUnsupported = errors.New("operation not supported by this database engine")

// ErrInvalidName is wrapped by name validation failures.
var ErrInvalidName = errors.New("invalid database name")

// ErrInvalidUsername is wrapped by login validation failures.
var ErrInvalidUsername = errors.New("invalid database username")

// ErrInvalidPassword is wrapped by password validation failures.
var ErrInvalidPassword = errors.New("invalid database password")

var (
	mysqlDBNameRe     = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
	mysqlUsernameRe   = regexp.MustCompile(`^[A-Za-z0-9_]{1,32}$`)
	postgresNameRe    = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)
	mongoDBNameRe     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,63}$`)
	mongoUsernameRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,63}$`)
	redisUsernameRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	redisPrefixNameRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)
)

// registry maps every canonical engine name to its adapter.
var registry = func() map[string]Engine {
	list := []Engine{
		&mysqlEngine{name: "mysql"},
		&mysqlEngine{name: "mariadb"},
		&postgresEngine{},
		&mongoEngine{},
		&redisEngine{},
	}
	out := make(map[string]Engine, len(list)+4)
	for _, e := range list {
		out[e.Name()] = e
		for _, alias := range e.Aliases() {
			out[alias] = e
		}
	}
	return out
}()

// For resolves an engine adapter by canonical name or alias.
func For(name string) (Engine, bool) {
	e, ok := registry[strings.ToLower(strings.TrimSpace(name))]
	return e, ok
}

// Supported lists canonical engine names in stable order.
func Supported() []string {
	return []string{"mariadb", "mongodb", "mysql", "postgres", "redis"}
}

// ValidateAddress rejects anything that is not a plain hostname or IP. This
// is enforced for administrator-supplied hosts; it blocks schemes, paths,
// user-info and whitespace that could smuggle a different dial target.
func ValidateAddress(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" || len(addr) > 255 {
		return errors.New("host address is required (max 255 characters)")
	}
	if strings.ContainsAny(addr, " \t\r\n/@?#\\") {
		return errors.New("host address may contain only a hostname or IP address")
	}
	for _, r := range addr {
		if r < 0x21 || r == 0x7f {
			return errors.New("host address contains control characters")
		}
	}
	return nil
}

// RemoteName builds the deterministic remote database name for an instance
// allocation. It is safe for every engine that accepts the base alphabet and
// trims to maxLen with a short hash suffix so truncation cannot collide.
func RemoteName(instanceID int64, logical string, maxLen int) string {
	base := fmt.Sprintf("ks%d_%s", instanceID, sanitizeRemotePart(logical))
	if maxLen > 0 && len(base) > maxLen {
		suffix := "_" + shortHash(base)
		keep := maxLen - len(suffix)
		if keep < 1 {
			keep = 1
		}
		base = strings.TrimRight(base[:keep], "_") + suffix
	}
	return base
}

// RemoteUsername builds the deterministic login name for an instance
// allocation, respecting the engine's maximum identifier length.
func RemoteUsername(instanceID int64, logical string, maxLen int) string {
	base := fmt.Sprintf("ks%d_%s", instanceID, sanitizeRemotePart(logical))
	if maxLen > 0 && len(base) > maxLen {
		suffix := "_" + shortHash(base)
		keep := maxLen - len(suffix)
		if keep < 1 {
			keep = 1
		}
		base = strings.TrimRight(base[:keep], "_") + suffix
	}
	return base
}

func sanitizeRemotePart(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "db"
	}
	return out
}

func shortHash(s string) string {
	// FNV-1a is sufficient here: the suffix only spaces truncation, the real
	// uniqueness guarantee is the (host_id, remote_name) DB constraint.
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return fmt.Sprintf("%06x", h&0xffffff)
}
