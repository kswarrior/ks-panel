package drivers

import (
	"encoding/json"
	"os/exec"
	"testing"
)

func TestMetricsShellScriptEmitsNetworkInterfaces(t *testing.T) {
	out, err := exec.Command("/bin/sh", "-c", metricsShellScript).Output()
	if err != nil {
		t.Fatalf("metrics shell script: %v", err)
	}
	var metrics map[string]any
	if err := json.Unmarshal(out, &metrics); err != nil {
		t.Fatalf("decode metrics: %v (%s)", err, string(out))
	}
	for _, key := range []string{"cpu_pct", "mem_used", "mem_total", "disk_used", "disk_total", "net_in", "net_out", "net_interfaces", "load1", "uptime"} {
		if _, ok := metrics[key]; !ok {
			t.Fatalf("missing %q in %v", key, metrics)
		}
	}
	if _, ok := metrics["net_interfaces"].([]any); !ok {
		t.Fatalf("net_interfaces is not an array: %T", metrics["net_interfaces"])
	}
}

func TestMarkMetricsScope(t *testing.T) {
	got := markMetricsScope(`{"cpu_pct":1}`, "host")
	var metrics map[string]any
	if err := json.Unmarshal([]byte(got), &metrics); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if metrics["metrics_scope"] != "host" || metrics["net_scope"] != "host" {
		t.Fatalf("scope = %v", metrics)
	}
	if markMetricsScope("", "host") != "" || markMetricsScope("{}", "host") != "{}" {
		t.Fatalf("empty blobs must pass through unchanged")
	}
}
