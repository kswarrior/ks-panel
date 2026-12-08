package dbprov

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type postgresEngine struct{}

func (*postgresEngine) Name() string             { return "postgres" }
func (*postgresEngine) Aliases() []string        { return []string{"postgresql", "pg"} }
func (*postgresEngine) DefaultPort() int         { return 5432 }
func (*postgresEngine) MaxDatabaseNameLen() int  { return 63 }
func (*postgresEngine) MaxUsernameLen() int      { return 63 }
func (*postgresEngine) BackupMode() string       { return "pg_dump" }

func (*postgresEngine) ValidateDatabaseName(name string) error {
	if !postgresNameRe.MatchString(name) {
		return fmt.Errorf("%w: PostgreSQL names must be 1-63 lowercase letters, digits or underscores and start with a letter or underscore", ErrInvalidName)
	}
	return nil
}

func (*postgresEngine) ValidateUsername(name string) error {
	if !postgresNameRe.MatchString(name) {
		return fmt.Errorf("%w: PostgreSQL usernames must be 1-63 lowercase letters, digits or underscores and start with a letter or underscore", ErrInvalidUsername)
	}
	return nil
}

func (*postgresEngine) ValidatePassword(password string) error { return ValidatePassword(password) }

func (*postgresEngine) GeneratePassword() (string, error) { return GeneratePassword() }

func (e *postgresEngine) dsn(host Host, user, password, database string) string {
	u := url.URL{
		Scheme: "postgres",
		Host:   net.JoinHostPort(host.Address, strconv.Itoa(host.Port)),
		Path:   "/" + database,
	}
	if user != "" {
		u.User = url.UserPassword(user, password)
	}
	q := u.Query()
	q.Set("sslmode", hostOption(host, "sslmode", defaultPGSSLMode(host.TLS)))
	q.Set("connect_timeout", "8")
	u.RawQuery = q.Encode()
	return u.String()
}

func defaultPGSSLMode(tls bool) string {
	if tls {
		return "require"
	}
	return "disable"
}

func (e *postgresEngine) openAdmin(ctx context.Context, host Host) (*sql.DB, error) {
	db, err := sql.Open("pgx", e.dsn(host, host.AdminUsername, host.AdminPassword, "postgres"))
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect: %w", err)
	}
	return db, nil
}

func (e *postgresEngine) Test(ctx context.Context, host Host) (string, error) {
	db, err := e.openAdmin(ctx, host)
	if err != nil {
		return "", err
	}
	defer db.Close()
	var version string
	if err := db.QueryRowContext(ctx, "SELECT version()").Scan(&version); err != nil {
		return "", fmt.Errorf("read version: %w", err)
	}
	return version, nil
}

func (e *postgresEngine) Provision(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateDatabaseName(res.Name); err != nil {
		return err
	}
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	quotedPW, err := SQLStringLiteral(res.Password, false)
	if err != nil {
		return err
	}
	db, err := e.openAdmin(ctx, host)
	if err != nil {
		return err
	}
	defer db.Close()

	var exists int
	err = db.QueryRowContext(ctx, "SELECT 1 FROM pg_roles WHERE rolname = $1", res.Username).Scan(&exists)
	switch {
	case err == sql.ErrNoRows:
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`CREATE ROLE "%s" LOGIN PASSWORD %s`, res.Username, quotedPW)); err != nil {
			return fmt.Errorf("create role: %w", err)
		}
	case err != nil:
		return fmt.Errorf("inspect role: %w", err)
	default:
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`ALTER ROLE "%s" WITH LOGIN PASSWORD %s`, res.Username, quotedPW)); err != nil {
			return fmt.Errorf("update role: %w", err)
		}
	}

	exists = 0
	err = db.QueryRowContext(ctx, "SELECT 1 FROM pg_database WHERE datname = $1", res.Name).Scan(&exists)
	switch {
	case err == sql.ErrNoRows:
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`CREATE DATABASE "%s" OWNER "%s"`, res.Name, res.Username)); err != nil {
			return fmt.Errorf("create database: %w", err)
		}
	case err != nil:
		return fmt.Errorf("inspect database: %w", err)
	default:
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`ALTER DATABASE "%s" OWNER TO "%s"`, res.Name, res.Username)); err != nil {
			return fmt.Errorf("set database owner: %w", err)
		}
	}

	stmts := []string{
		fmt.Sprintf(`GRANT CONNECT ON DATABASE "%s" TO "%s"`, res.Name, res.Username),
		fmt.Sprintf(`REVOKE ALL ON DATABASE "%s" FROM PUBLIC`, res.Name),
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("provision: %w", err)
		}
	}
	return nil
}

func (e *postgresEngine) RotatePassword(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	quotedPW, err := SQLStringLiteral(res.Password, false)
	if err != nil {
		return err
	}
	db, err := e.openAdmin(ctx, host)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`ALTER ROLE "%s" WITH LOGIN PASSWORD %s`, res.Username, quotedPW)); err != nil {
		return fmt.Errorf("rotate password: %w", err)
	}
	return nil
}

func (e *postgresEngine) Drop(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateDatabaseName(res.Name); err != nil {
		return err
	}
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	db, err := e.openAdmin(ctx, host)
	if err != nil {
		return err
	}
	defer db.Close()
	_, _ = db.ExecContext(ctx,
		`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`,
		res.Name)
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS "%s"`, res.Name)); err != nil {
		return fmt.Errorf("drop database: %w", err)
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`DROP ROLE IF EXISTS "%s"`, res.Username)); err != nil {
		return fmt.Errorf("drop role: %w", err)
	}
	return nil
}

func (e *postgresEngine) TestCredentials(ctx context.Context, host Host, res Resource) error {
	db, err := sql.Open("pgx", e.dsn(host, res.Username, res.Password, res.Name))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("authenticate: %w", err)
	}
	var one int
	if err := db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil || one != 1 {
		return fmt.Errorf("query failed: %w", err)
	}
	var current string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&current); err != nil {
		return fmt.Errorf("read database: %w", err)
	}
	if current != res.Name {
		return fmt.Errorf("connected to unexpected database %q", current)
	}
	return nil
}

func (*postgresEngine) ConnectionURI(host Host, res Resource) string {
	u := url.URL{
		Scheme: "postgresql",
		Host:   publicHostPort(host),
		Path:   "/" + res.Name,
		User:   url.UserPassword(res.Username, res.Password),
	}
	q := u.Query()
	q.Set("sslmode", hostOption(host, "sslmode", defaultPGSSLMode(host.TLS)))
	u.RawQuery = q.Encode()
	return u.String()
}

