package modengine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/example/kspanel/internal/models"
)

// TestActiveSlotsDeterministicOrder locks the slot priority contract: the
// registry is ordered by manifest `order` (lower first), then by owning mod
// slug and slot name, regardless of activation order or Go map iteration.
func TestActiveSlotsDeterministicOrder(t *testing.T) {
	t.Setenv("KSPANEL_DB", filepath.Join(t.TempDir(), "kspanel.db"))
	eng := New()

	mods := []*models.Mod{
		{
			Slug:     "zeta",
			Version:  "1.0.0",
			Manifest: []byte(`{"slug":"zeta","version":"1.0.0","engineVersion":2,"slots":[{"name":"dashboard.cards","component":"ZLast","order":5},{"name":"dashboard.cards","component":"ZFirst","order":-1}]}`),
		},
		{
			Slug:     "alpha",
			Version:  "1.0.0",
			Manifest: []byte(`{"slug":"alpha","version":"1.0.0","engineVersion":2,"slots":[{"name":"dashboard.cards","component":"A","order":5},{"name":"dashboard.cards","component":"A0","order":0}]}`),
		},
	}
	for _, m := range mods {
		if err := eng.Activate(context.Background(), m); err != nil {
			t.Fatalf("Activate(%s): %v", m.Slug, err)
		}
	}
	defer eng.Deactivate("zeta")
	defer eng.Deactivate("alpha")

	slots := eng.ActiveSlots()
	want := []string{"zeta:ZFirst", "alpha:A0", "alpha:A", "zeta:ZLast"}
	if len(slots) != len(want) {
		t.Fatalf("got %d slots, want %d: %#v", len(slots), len(want), slots)
	}
	for i, w := range want {
		got := slots[i].Mod + ":" + slots[i].Component
		if got != w {
			t.Fatalf("slot[%d] = %q, want %q (full: %#v)", i, got, w, slots)
		}
	}

	// A registry rebuild (deactivate/reactivate of an unrelated ordering) must
	// not reshuffle the remaining entries.
	eng.Deactivate("zeta")
	remaining := eng.ActiveSlots()
	if len(remaining) != 2 || remaining[0].Component != "A0" || remaining[1].Component != "A" {
		t.Fatalf("remaining slots not deterministic: %#v", remaining)
	}
}
