package handlers

import (
	"database/sql"
	"testing"

	"github.com/example/kspanel/internal/repository"
	_ "modernc.org/sqlite"
)

func TestExtractPortInputs(t *testing.T) {
	cfg := map[string]any{
		"ports": []any{
			map[string]any{"host": "25599", "container": "25565", "protocol": "TCP"}, // strings + upper proto
			map[string]any{"host": float64(8080), "container": float64(80)},          // numbers, default proto
			map[string]any{"host": 0, "container": 80},                               // invalid host skipped
			map[string]any{"host": 9000, "container": 9000, "protocol": "sctp"},      // bad proto skipped
			map[string]any{"host": "25599", "container": "25565"},                    // duplicate skipped
		},
	}
	got := extractPortInputs(cfg)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(got), got)
	}
	if got[0].Host != 25599 || got[0].Container != 25565 || got[0].Protocol != "tcp" {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1].Host != 8080 || got[1].Container != 80 || got[1].Protocol != "tcp" {
		t.Fatalf("got[1] = %+v", got[1])
	}
}

func TestSeedInstancePortsRoundTrip(t *testing.T) {
	con, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer con.Close()
	for _, stmt := range []string{
		`CREATE TABLE instance_ports (id INTEGER PRIMARY KEY AUTOINCREMENT, instance_id INTEGER NOT NULL, host_port INTEGER NOT NULL, container_port INTEGER NOT NULL, protocol TEXT NOT NULL DEFAULT 'tcp', ip TEXT NOT NULL DEFAULT '', created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
	} {
		if _, err := con.Exec(stmt); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	cfg := map[string]any{"ports": []any{map[string]any{"host": "25599", "container": "25565"}}}

	// Non-docker kinds must not seed.
	seedInstancePorts(con, 1, "lxd", cfg)
	var n int
	if err := con.QueryRow(`SELECT COUNT(*) FROM instance_ports`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("lxd seeded %d rows, want 0", n)
	}

	seedInstancePorts(con, 1, "docker", cfg)
	rows, err := repository.NewInstancePortRepository(con).List(1)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 1 || rows[0].HostPort != 25599 || rows[0].ContainerPort != 25565 || rows[0].Protocol != "tcp" {
		t.Fatalf("rows = %+v", rows)
	}

	// Re-seeding replaces instead of duplicating.
	seedInstancePorts(con, 1, "docker", map[string]any{"ports": []any{
		map[string]any{"host": 18081, "container": 81},
	}})
	rows, _ = repository.NewInstancePortRepository(con).List(1)
	if len(rows) != 1 || rows[0].HostPort != 18081 {
		t.Fatalf("after reseed rows = %+v", rows)
	}
}
