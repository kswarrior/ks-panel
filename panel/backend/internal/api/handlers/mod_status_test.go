package handlers

import (
	"testing"

	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/modengine"
)

func TestEvaluateModStatus(t *testing.T) {
	modengine.Default().SetEnabled(true)

	ready := &models.Mod{
		ID: 1, Slug: "status-ready", Version: "1.0.0", EngineVersion: 2,
		Manifest: []byte(`{"name":"Ready","slug":"status-ready","version":"1.0.0","engineVersion":2}`),
	}
	if got := evaluateModStatus(ready, 0, []*models.Mod{ready}); got.State != ModLifecycleReady {
		t.Fatalf("ready state = %q (%s), want %q", got.State, got.Reason, ModLifecycleReady)
	}
	if got := evaluateModStatus(ready, 2, []*models.Mod{ready}); got.State != ModLifecyclePending || got.Pending != 2 {
		t.Fatalf("pending state = %#v, want pending with 2 grants", got)
	}

	blocked := &models.Mod{
		ID: 2, Slug: "status-blocked", Version: "1.0.0", EngineVersion: 2,
		Manifest: []byte(`{"apiVersion":3,"name":"Blocked","slug":"status-blocked","version":"1.0.0","engineVersion":3,"requires":{"missing-mod":"*"}}`),
	}
	if got := evaluateModStatus(blocked, 0, []*models.Mod{blocked}); got.State != ModLifecycleBlocked || len(got.Dependencies) == 0 {
		t.Fatalf("blocked state = %#v, want blocked with dependency issue", got)
	}

	incompatible := &models.Mod{
		ID: 3, Slug: "status-incompatible", Version: "1.0.0", EngineVersion: 2,
		Manifest: []byte(`{"apiVersion":3,"name":"Incompatible","slug":"status-incompatible","version":"1.0.0","engineVersion":3,"requires":{"panel":">=999.0.0"}}`),
	}
	if got := evaluateModStatus(incompatible, 0, []*models.Mod{incompatible}); got.State != ModLifecycleIncompatible || got.Incompatible == nil {
		t.Fatalf("incompatible state = %#v, want incompatible", got)
	}

	active := &models.Mod{
		ID: 4, Slug: "status-active", Version: "1.0.0", EngineVersion: 2, Active: true,
		Manifest: []byte(`{"name":"Active","slug":"status-active","version":"1.0.0","engineVersion":2}`),
	}
	if got := evaluateModStatus(active, 0, []*models.Mod{active}); got.State != ModLifecycleRunning {
		t.Fatalf("active state = %q (%s), want %q", got.State, got.Reason, ModLifecycleRunning)
	}
}
