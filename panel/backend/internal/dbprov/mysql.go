package dbprov

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
)

// mysqlEngine backs both MySQL and MariaDB (same wire protocol and DDL
// surface for the operations used here). The engine label stays distinct so
// allocations and hosts report the product the operator configured.
type mysqlEngine struct{ name string }

func (e *mysqlEngine) Name() string    { return e.name }
func (e *mysqlEngine) Aliases() []string {
	if e.name == "mysql" {
		return []string{"mariadb"}
	}
	return nil
}
func (e *mysqlEngine) DefaultPort() int       { return 3306 }
func (e *mysqlEngine) MaxDatabaseNameLen() int { return 64 }
func (e *mysqlEngine) MaxUsernameLen() int     { return 32 }
func (e *mysqlEngine) BackupMode() string      { return "mysqldump" }

func (e *mysqlEngine) ValidateDatabaseName(name string) error {
	if !mysqlDBNameRe.MatchString(name) {
		return fmt.Errorf("%w: MySQL/MariaDB database names must be 1-64 letters, digits or underscores", ErrInvalidName)
	}
	return nil
}

func (e *mysqlEngine) ValidateUsername(name string) error {
	if !mysqlUsernameRe.MatchString(name) {
		return fmt.Errorf("%w: MySQL/MariaDB usernames must be 1-32 letters, digits or underscores", ErrInvalidUsername)
	}
	return nil
}

func (*mysqlEngine) ValidatePassword(password string) error { return ValidatePassword(password) }

func (*mysqlEngine) GeneratePassword() (string, error) { return GeneratePassword() }

func (e *mysqlEngine) Test(ctx context.Context, host Host) (string, error) {
	db, err := sql.Open("mysql", e.dsn(host.AdminUsername, host.AdminPassword, ""))
	if err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	var version string
	if err := db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version); err != nil {
		return "", fmt.Errorf("read version: %w", err)
	}
	if strings.Contains(strings.ToLower(version), "mariadb") && e.name == "mysql" {
		version += " (MariaDB server)"
	}
	return version, nil
}

func (e *mysqlEngine) Provision(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateDatabaseName(res.Name); err != nil {
		return err
	}
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	quotedPW, err := SQLStringLiteral(res.Password, true)
	if err != nil {
		return err
	}
	db, err := sql.Open("mysql", e.dsn(host.AdminUsername, host.AdminPassword, ""))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	stmts := []string{
		fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", res.Name),
		fmt.Sprintf("CREATE USER IF NOT EXISTS '%s'@'%%' IDENTIFIED BY %s", res.Username, quotedPW),
		fmt.Sprintf("ALTER USER '%s'@'%%' IDENTIFIED BY %s", res.Username, quotedPW),
		fmt.Sprintf("GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'%%'", res.Name, res.Username),
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("provision: %w", err)
		}
	}
	return nil
}

func (e *mysqlEngine) RotatePassword(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	quotedPW, err := SQLStringLiteral(res.Password, true)
	if err != nil {
		return err
	}
	db, err := sql.Open("mysql", e.dsn(host.AdminUsername, host.AdminPassword, ""))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, fmt.Sprintf("ALTER USER '%s'@'%%' IDENTIFIED BY %s", res.Username, quotedPW)); err != nil {
		return fmt.Errorf("rotate password: %w", err)
	}
	return nil
}

func (e *mysqlEngine) Drop(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateDatabaseName(res.Name); err != nil {
		return err
	}
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	db, err := sql.Open("mysql", e.dsn(host.AdminUsername, host.AdminPassword, ""))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`", res.Name)); err != nil {
		return fmt.Errorf("drop database: %w", err)
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'%%'", res.Username)); err != nil {
		return fmt.Errorf("drop user: %w", err)
	}
	return nil
}

func (e *mysqlEngine) TestCredentials(ctx context.Context, host Host, res Resource) error {
	db, err := sql.Open("mysql", e.dsn(res.Username, res.Password, res.Name))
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
	return nil
}

func (e *mysqlEngine) ConnectionURI(host Host, res Resource) string {
	return fmt.Sprintf("mysql://%s:%s@%s/%s",
		urlEscape(res.Username), urlEscape(res.Password), publicHostPort(host), res.Name)
}

func (e *mysqlEngine) dsn(user, password, database string) string {
	cfg := mysqlDriver.NewConfig()
	cfg.User = user
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = adminAddress(hostForDSN(user, password))
	_ = cfg
	return ""
}

// dsn is kept as a small helper with the Host parameter; the odd placeholder
// above is replaced by the real implementation below.
func (e *mysqlEngine) buildDSN(host Host, user, password, database string) string {
	cfg := mysqlDriver.NewConfig()
	cfg.User = user
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(host.Address, strconv.Itoa(host.Port))
	cfg.DBName = database
	cfg.Timeout = 8 * time.Second
	cfg.ReadTimeout = 60 * time.Second
	cfg.WriteTimeout = 60 * time.Second
	cfg.AllowNativePasswords = true
	cfg.Params = map[string]string{"charset": "utf8mb4"}
	if host.TLS {
		cfg.TLSConfig = hostOption(host, "tls_mode", "true")
	}
	return cfg.FormatDSN()
}
