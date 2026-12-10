package db

import (
	"path/filepath"
	"testing"

	"github.com/example/kspanel/internal/specyaml"
)

// TestSeedCoreInsertsMinecraftTemplate pins the automatic template seed: a
// fresh database gets the code-owned Minecraft blueprint (java_version default
// 21, image resolved from that env var), and replaying the seed stays a
// single row. Only catalog entries flagged Seeded are inserted — the rest of
// the library remains explicit-import only.
func TestSeedCoreInsertsMinecraftTemplate(t *testing.T) {
	dir := t.TempDir()
	d, err := NewDialect("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	con, err := d.Open(filepath.Join(dir, "templates.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer con.Close()

	if err := EnsureSchemaAndSeed(d, con); err != nil {
		t.Fatalf("seed: %v", err)
	}

	var image, spec string
	if err := con.QueryRow(`SELECT image, spec FROM templates WHERE name = 'Minecraft'`).Scan(&image, &spec); err != nil {
		t.Fatalf("seeded Minecraft template missing: %v", err)
	}
	if image != "eclipse-temurin:${java_version}-jre" {
		t.Fatalf("minecraft image = %q, want the java_version-resolved image", image)
	}
	m, err := specyaml.Parse(spec)
	if err != nil {
		t.Fatalf("seeded spec does not parse: %v", err)
	}
	env, _ := m["env"].([]any)
	if len(env) < 3 {
		t.Fatalf("seeded spec lost its env rows: %#v", m["env"])
	}
	java, _ := env[0].(map[string]any)
	if java["name"] != "java_version" || java["default"] != "21" {
		t.Fatalf("java_version must default to 21: %#v", env[0])
	}

	var total int
	if err := con.QueryRow(`SELECT COUNT(*) FROM templates`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Fatalf("only Seeded catalog entries must be inserted, got %d templates", total)
	}

	if err := EnsureSchemaAndSeed(d, con); err != nil {
		t.Fatalf("re-seed: %v", err)
	}
	var n int
	if err := con.QueryRow(`SELECT COUNT(*) FROM templates WHERE name = 'Minecraft'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("re-seed duplicated the template: %d rows", n)
	}
}
