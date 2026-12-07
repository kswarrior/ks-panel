package monitoring

import (
	"encoding/json"
	"testing"
	"time"
)

func decodeMetrics(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("decode metrics: %v (%s)", err, raw)
	}
	return out
}

func TestApplyNetworkRatesComputesDelta(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 10, 0, time.UTC)
	prev := `{"net_in":1000,"net_out":2000,"net_interfaces":[{"name":"eth0"}]}`
	cur := `{"net_in":3000,"net_out":4000,"net_interfaces":[{"name":"eth0"}]}`
	got := decodeMetrics(t, ApplyNetworkRates(prev, now.Add(-10*time.Second), cur, now))
	if got["net_rx_rate"] != float64(200) || got["net_tx_rate"] != float64(200) {
		t.Fatalf("rates = %v/%v, want 200/200", got["net_rx_rate"], got["net_tx_rate"])
	}
	if got["net_rate_available"] != true {
		t.Fatalf("net_rate_available = %v", got["net_rate_available"])
	}
	if _, ok := got["net_counter_reset"]; ok {
		t.Fatalf("unexpected reset flag: %v", got)
	}
}

func TestApplyNetworkRatesHandlesCounterReset(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 10, 0, time.UTC)
	prev := `{"net_rx":5000,"net_tx":5000}`
	cur := `{"net_rx":500,"net_tx":6000}`
	got := decodeMetrics(t, ApplyNetworkRates(prev, now.Add(-10*time.Second), cur, now))
	if got["net_rx_rate"] != float64(0) || got["net_tx_rate"] != float64(100) {
		t.Fatalf("rates = %v/%v, want 0/100", got["net_rx_rate"], got["net_tx_rate"])
	}
	if got["net_counter_reset"] != true {
		t.Fatalf("reset flag = %v", got["net_counter_reset"])
	}
}

func TestApplyNetworkRatesRejectsInterfaceChange(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 10, 0, time.UTC)
	prev := `{"net_in":1000,"net_out":1000,"net_interfaces":[{"name":"eth0"}]}`
	cur := `{"net_in":3000,"net_out":3000,"net_interfaces":[{"name":"ens3"}]}`
	got := decodeMetrics(t, ApplyNetworkRates(prev, now.Add(-10*time.Second), cur, now))
	if _, ok := got["net_rx_rate"]; ok {
		t.Fatalf("rate should be omitted after interface change: %v", got)
	}
	if got["net_interface_changed"] != true {
		t.Fatalf("interface change flag = %v", got["net_interface_changed"])
	}
}

func TestApplyNetworkRatesRejectsLongGap(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 10, 0, time.UTC)
	prev := `{"net_in":1000,"net_out":1000}`
	cur := `{"net_in":3000,"net_out":3000}`
	got := decodeMetrics(t, ApplyNetworkRates(prev, now.Add(-10*time.Minute), cur, now))
	if _, ok := got["net_rx_rate"]; ok {
		t.Fatalf("rate should be omitted after a long gap: %v", got)
	}
}

func TestApplyNetworkRatesWithoutPreviousSample(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 10, 0, time.UTC)
	cur := `{"net_in":3000,"net_out":3000}`
	got := decodeMetrics(t, ApplyNetworkRates("", time.Time{}, cur, now))
	if _, ok := got["net_rx_rate"]; ok {
		t.Fatalf("rate should be omitted without a previous sample: %v", got)
	}
}
