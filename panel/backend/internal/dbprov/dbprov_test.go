package dbprov

import (
	"strings"
	"testing"
)

func TestPasswordGenerationAndPolicy(t *testing.T) {
	pw, err := GeneratePassword()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(pw) != 24 {
		t.Fatalf("password length = %d, want 24", len(pw))
	}
	if strings.ContainsAny(pw, "0O1lI") {
		t.Fatalf("generated password contains ambiguous characters: %q", pw)
	}
	if err := ValidatePassword(pw); err != nil {
		t.Fatalf("generated password failed validation: %v", err)
	}
	for _, bad := range []string{"", "short", strings.Repeat("a", 129), "has space", "has\x00nul"} {
		if err := ValidatePassword(bad); err == nil {
			t.Fatalf("password %q was accepted", bad)
		}
	}
}

func TestValidateAddress(t *testing.T) {
	for _, good := range []string{"db1.internal", "10.0.0.5", "db-1.example.com", "::1", "2001:db8::10"} {
		if err := ValidateAddress(good); err != nil {
			t.Fatalf("address %q rejected: %v", good, err)
		}
	}
	for _, bad := range []string{"", "mysql://host", "user@host", "host/path", "host name", "host\nname", strings.Repeat("a", 256)} {
		if err := ValidateAddress(bad); err == nil {
			t.Fatalf("address %q was accepted", bad)
		}
	}
}

func TestRemoteIdentifiersAreBoundedAndStable(t *testing.T) {
	for _, engineName := range Supported() {
		adapter, ok := For(engineName)
		if !ok {
			t.Fatalf("engine %q missing from registry", engineName)
		}
		long := strings.Repeat("Very-Long_Database Name ", 8)
		name := RemoteName(1234, long, adapter.MaxDatabaseNameLen())
		user := RemoteUsername(1234, long, adapter.MaxUsernameLen())
		if len(name) > adapter.MaxDatabaseNameLen() {
			t.Fatalf("%s: name %q length %d exceeds %d", engineName, name, len(name), adapter.MaxDatabaseNameLen())
		}
		if len(user) > adapter.MaxUsernameLen() {
			t.Fatalf("%s: username %q length %d exceeds %d", engineName, user, len(user), adapter.MaxUsernameLen())
		}
		if err := adapter.ValidateDatabaseName(name); err != nil {
			t.Fatalf("%s: generated name %q invalid: %v", engineName, name, err)
		}
		if err := adapter.ValidateUsername(user); err != nil {
			t.Fatalf("%s: generated username %q invalid: %v", engineName, user, err)
		}
		if again := RemoteName(1234, long, adapter.MaxDatabaseNameLen()); again != name {
			t.Fatalf("%s: name not deterministic", engineName)
		}
		if !strings.HasPrefix(name, "ks1234_") {
			t.Fatalf("%s: name %q lost the instance prefix", engineName, name)
		}
	}
}

func TestBackupCommandsNeverPutPasswordInArguments(t *testing.T) {
	cases := []struct {
		engine string
		envKey string
	}{
		{"mysql", "MYSQL_PWD="},
		{"mariadb", "MYSQL_PWD="},
		{"postgres", "PGPASSWORD="},
	}
	for _, tc := range cases {
		host := Host{Address: "db.example.com", Port: 4242, AdminUsername: "root", AdminPassword: "super-secret-pass"}
		res := Resource{Name: "ks7_app", Username: "ks7_app", Password: "unused"}
		dump, err := DumpCommand(tc.engine, host, res)
		if err != nil {
			t.Fatalf("%s dump: %v", tc.engine, err)
		}
		restore, err := RestoreCommand(tc.engine, host, res)
		if err != nil {
			t.Fatalf("%s restore: %v", tc.engine, err)
		}
		for _, cmd := range []ToolCommand{dump, restore} {
			for _, arg := range cmd.Args {
				if strings.Contains(arg, host.AdminPassword) {
					t.Fatalf("%s: password leaked into argv: %q", tc.engine, cmd.Args)
				}
			}
			found := false
			for _, env := range cmd.Env {
				if strings.HasPrefix(env, tc.envKey) {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s: missing %s in command environment", tc.engine, tc.envKey)
			}
			for _, c := range cmd.Candidates {
				if c == "" {
					t.Fatalf("%s: empty tool candidate", tc.engine)
				}
			}
		}
	}
	for _, engineName := range []string{"mongodb", "redis"} {
		if _, err := DumpCommand(engineName, Host{}, Resource{Name: "ks1_app"}); err == nil {
			t.Fatalf("%s unexpectedly reports a backup command", engineName)
		}
		if BackupSupported(engineName) {
			t.Fatalf("%s unexpectedly reports backup support", engineName)
		}
	}
}

func TestConnectionURIs(t *testing.T) {
	host := Host{Address: "db.example.com", Port: 5432, PublicAddress: "public.example.com", PublicPort: 15432, TLS: true}
	for _, engineName := range Supported() {
		adapter, _ := For(engineName)
		res := Resource{Name: "ks1_app", Username: "ks1_app", Password: "p@ss:word/1"}
		uri := adapter.ConnectionURI(host, res)
		if !strings.Contains(uri, "public.example.com") || !strings.Contains(uri, "15432") {
			t.Fatalf("%s: URI %q does not use the public endpoint", engineName, uri)
		}
		if !strings.Contains(uri, "ks1_app") {
			t.Fatalf("%s: URI %q missing username", engineName, uri)
		}
		if strings.Contains(uri, "p@ss:word/1") {
			t.Fatalf("%s: URI %q contains an unescaped password", engineName, uri)
		}
	}
}

func TestRegistryAliases(t *testing.T) {
	for alias, want := range map[string]string{
		"mysql": "mysql", "mariadb": "mariadb", "postgres": "postgres",
		"postgresql": "postgres", "pg": "postgres", "mongo": "mongodb", "redis": "redis",
	} {
		adapter, ok := For(alias)
		if !ok || adapter.Name() != want {
			t.Fatalf("For(%q) = (%v,%v), want %q", alias, adapter, ok, want)
		}
	}
	if _, ok := For("oracle"); ok {
		t.Fatal("unsupported engine resolved")
	}
}
