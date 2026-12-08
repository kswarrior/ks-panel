package dbprov

import (
	"fmt"
	"strconv"
)

// ToolCommand describes one external client invocation used for logical
// backups/restores. Passwords travel via the process environment, never as
// command-line arguments, so they cannot leak through process listings.
type ToolCommand struct {
	Candidates []string
	Args       []string
	Env        []string
	Extension  string
}

// DumpCommand builds the engine-specific backup command.
func DumpCommand(engineName string, host Host, res Resource) (ToolCommand, error) {
	engine, ok := For(engineName)
	if !ok {
		return ToolCommand{}, fmt.Errorf("unknown engine %q", engineName)
	}
	if engine.BackupMode() == "" {
		return ToolCommand{}, fmt.Errorf("%w: %s does not support panel-managed logical backups; use the engine's native snapshot tooling", ErrUnsupported, engine.Name())
	}
	switch engine.BackupMode() {
	case "mysqldump":
		if err := engine.ValidateDatabaseName(res.Name); err != nil {
			return ToolCommand{}, err
		}
		return ToolCommand{
			Candidates: []string{"mysqldump", "mariadb-dump"},
			Args: []string{
				"--host=" + host.Address,
				"--port=" + strconv.Itoa(host.Port),
				"--user=" + host.AdminUsername,
				"--single-transaction",
				"--quick",
				"--skip-lock-tables",
				"--no-tablespaces",
				"--default-character-set=utf8mb4",
				"--databases", res.Name,
			},
			Env:       []string{"MYSQL_PWD=" + host.AdminPassword},
			Extension: ".sql",
		}, nil
	case "pg_dump":
		if err := engine.ValidateDatabaseName(res.Name); err != nil {
			return ToolCommand{}, err
		}
		return ToolCommand{
			Candidates: []string{"pg_dump"},
			Args: []string{
				"--host=" + host.Address,
				"--port=" + strconv.Itoa(host.Port),
				"--username=" + host.AdminUsername,
				"--no-password",
				"--format=custom",
				"--no-owner",
				"--no-privileges",
				res.Name,
			},
			Env: []string{
				"PGPASSWORD=" + host.AdminPassword,
				"PGCONNECT_TIMEOUT=10",
				"PGSSLMODE=" + hostOption(host, "sslmode", defaultPGSSLMode(host.TLS)),
			},
			Extension: ".dump",
		}, nil
	default:
		return ToolCommand{}, fmt.Errorf("%w: no backup command for %s", ErrUnsupported, engine.Name())
	}
}

// RestoreCommand builds the engine-specific restore command. The handler
// feeds the backup file on stdin.
func RestoreCommand(engineName string, host Host, res Resource) (ToolCommand, error) {
	engine, ok := For(engineName)
	if !ok {
		return ToolCommand{}, fmt.Errorf("unknown engine %q", engineName)
	}
	switch engine.BackupMode() {
	case "mysqldump":
		if err := engine.ValidateDatabaseName(res.Name); err != nil {
			return ToolCommand{}, err
		}
		return ToolCommand{
			Candidates: []string{"mysql", "mariadb"},
			Args: []string{
				"--host=" + host.Address,
				"--port=" + strconv.Itoa(host.Port),
				"--user=" + host.AdminUsername,
				"--default-character-set=utf8mb4",
				res.Name,
			},
			Env: []string{"MYSQL_PWD=" + host.AdminPassword},
		}, nil
	case "pg_dump":
		if err := engine.ValidateDatabaseName(res.Name); err != nil {
			return ToolCommand{}, err
		}
		return ToolCommand{
			Candidates: []string{"pg_restore"},
			Args: []string{
				"--host=" + host.Address,
				"--port=" + strconv.Itoa(host.Port),
				"--username=" + host.AdminUsername,
				"--no-password",
				"--no-owner",
				"--no-privileges",
				"--clean",
				"--if-exists",
				"--dbname=" + res.Name,
			},
			Env: []string{
				"PGPASSWORD=" + host.AdminPassword,
				"PGCONNECT_TIMEOUT=10",
				"PGSSLMODE=" + hostOption(host, "sslmode", defaultPGSSLMode(host.TLS)),
			},
		}, nil
	default:
		return ToolCommand{}, fmt.Errorf("%w: %s does not support panel-managed restores", ErrUnsupported, engine.Name())
	}
}

// BackupSupported reports whether the engine has a panel-managed backup mode.
func BackupSupported(engineName string) bool {
	engine, ok := For(engineName)
	return ok && engine.BackupMode() != ""
}
