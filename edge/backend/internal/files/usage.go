package files

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// usageHost reports real filesystem capacity for a host path. Unsupported
// platforms return supported:false with a reason rather than fabricated
// numbers.
func usageHost(w http.ResponseWriter, hostPath string) {
	u, err := hostDiskUsage(hostPath)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"supported": false,
			"reason":    err.Error(),
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(u)
}

// usageWorkload asks the workload's own df for capacity. Containers and VMs
// see their own (possibly quota-limited) filesystem, so reporting the edge's
// disk here would be wrong.
func usageWorkload(ctx context.Context, w http.ResponseWriter, ex workloadExec, filePath string) {
	out, stderr, code, err := ex.run(ctx, []string{"/bin/sh", "-c",
		"df -Pk -- " + shellQuote(filePath) + " 2>/dev/null | tail -n +2 | head -n 1"})
	if err != nil || code != 0 {
		reason := strings.TrimSpace(string(stderr))
		if reason == "" {
			reason = "df is not available in this workload"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"supported": false, "reason": reason})
		return
	}
	fields := strings.Fields(string(out))
	if len(fields) < 4 {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"supported": false, "reason": "df returned an unrecognised layout"})
		return
	}
	// df -Pk columns: filesystem 1024-blocks used available capacity mount
	total, err1 := strconv.ParseInt(fields[1], 10, 64)
	used, err2 := strconv.ParseInt(fields[2], 10, 64)
	free, err3 := strconv.ParseInt(fields[3], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"supported": false, "reason": "df returned non-numeric values"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"supported":    true,
		"total_bytes":  total * 1024,
		"used_bytes":   used * 1024,
		"free_bytes":   free * 1024,
		"quota_bytes":  nil,
		"filesystem":   fields[0],
		"mount":        strings.Join(fields[4:], " "),
	})
}
