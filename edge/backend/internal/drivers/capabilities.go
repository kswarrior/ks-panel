package drivers

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/example/ksedge/internal/drivers"
)

// CapabilitiesHandler returns an http.Handler that exposes the capabilities
// of all registered drivers. This allows the panel to query what each
// driver supports before deploying instances.
func CapabilitiesHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// Get all registered drivers and their capabilities
		type driverCap struct {
			Kind         string              `json:"kind"`
			Capabilities DriverCapabilities `json:"capabilities"`
		}

		var caps []driverCap
		for kind, drv := range Registry {
			caps = append(caps, driverCap{
				Kind:         kind,
				Capabilities: drv.Capabilities(),
			})
		}

		// Sort by kind for consistent output
		sort.Slice(caps, func(i, j int) bool {
			return caps[i].Kind < caps[j].Kind
		})

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      true,
			"drivers": caps,
		})
	})
}