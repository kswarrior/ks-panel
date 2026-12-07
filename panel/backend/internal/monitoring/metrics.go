// Package monitoring holds the small, transport-agnostic helpers shared by
// the panel's live-state readers and background sampler. It deliberately has
// no DB or HTTP dependencies so the rate rules can be unit-tested in isolation.
package monitoring

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
)

const (
	// NetRateMaxGap rejects a delta after a long gap: averaging a 10-minute
	// gap into "current" throughput is misleading, so the next two samples
	// re-establish the rate instead.
	NetRateMaxGap = 2 * time.Minute
	// NetRateMinGap rejects sub-second deltas from overlapping readers;
	// jitter at that scale makes the rate wildly unstable.
	NetRateMinGap = 500 * time.Millisecond
)

// ApplyNetworkRates derives net_rx_rate/net_tx_rate from the byte counters
// in the current blob and the previously cached blob. It is a no-op when the
// counters, timestamps or interface set cannot be compared safely. Reset
// counters are reported as a zero rate plus net_counter_reset=true rather
// than a huge spike.
func ApplyNetworkRates(prevJSON string, prevAt time.Time, curJSON string, now time.Time) string {
	cur, ok := decodeObject(curJSON)
	if !ok {
		return curJSON
	}
	delete(cur, "net_rx_rate")
	delete(cur, "net_tx_rate")
	delete(cur, "net_rate_available")
	delete(cur, "net_counter_reset")
	delete(cur, "net_interface_changed")

	prev, prevOK := decodeObject(prevJSON)
	if !prevOK || prevAt.IsZero() {
		return encodeObject(cur, curJSON)
	}

	curRx, curHasRx := firstInt(cur, "net_rx", "net_in")
	curTx, curHasTx := firstInt(cur, "net_tx", "net_out")
	if !curHasRx && !curHasTx {
		return encodeObject(cur, curJSON)
	}
	prevRx, prevHasRx := firstInt(prev, "net_rx", "net_in")
	prevTx, prevHasTx := firstInt(prev, "net_tx", "net_out")

	curSig, curHasIfaces := interfaceSignature(cur)
	prevSig, prevHasIfaces := interfaceSignature(prev)
	if curHasIfaces != prevHasIfaces || (curHasIfaces && prevHasIfaces && curSig != prevSig) {
		cur["net_interface_changed"] = true
		return encodeObject(cur, curJSON)
	}

	elapsed := now.Sub(prevAt)
	if elapsed < NetRateMinGap || elapsed > NetRateMaxGap {
		return encodeObject(cur, curJSON)
	}
	seconds := elapsed.Seconds()

	available := false
	reset := false
	if curHasRx && prevHasRx {
		if curRx >= prevRx {
			cur["net_rx_rate"] = float64(curRx-prevRx) / seconds
			available = true
		} else {
			cur["net_rx_rate"] = float64(0)
			reset = true
			available = true
		}
	}
	if curHasTx && prevHasTx {
		if curTx >= prevTx {
			cur["net_tx_rate"] = float64(curTx-prevTx) / seconds
			available = true
		} else {
			cur["net_tx_rate"] = float64(0)
			reset = true
			available = true
		}
	}
	if available {
		cur["net_rate_available"] = true
	}
	if reset {
		cur["net_counter_reset"] = true
	}
	return encodeObject(cur, curJSON)
}

func decodeObject(raw string) (map[string]any, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return nil, false
	}
	var obj map[string]any
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber() // keep 64-bit byte counters exact (>2^53 would lose precision as float64)
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

func encodeObject(obj map[string]any, fallback string) string {
	b, err := json.Marshal(obj)
	if err != nil {
		return fallback
	}
	return string(b)
}

func firstInt(obj map[string]any, keys ...string) (int64, bool) {
	for _, key := range keys {
		raw, ok := obj[key]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case float64:
			return int64(v), true
		case float32:
			return int64(v), true
		case int:
			return int64(v), true
		case int64:
			return v, true
		case int32:
			return int64(v), true
		case json.Number:
			n, err := v.Int64()
			if err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

// interfaceSignature returns a sorted, comma-joined interface-name set. The
// bool distinguishes "no interface metadata" from "an empty list": only two
// absent sets are comparable (legacy/KVM counters), while an empty-vs-present
// transition is treated as a change to avoid mixing host and instance scopes.
func interfaceSignature(obj map[string]any) (string, bool) {
	raw, ok := obj["net_interfaces"]
	if !ok || raw == nil {
		return "", false
	}
	list, ok := raw.([]any)
	if !ok {
		return "", false
	}
	names := make([]string, 0, len(list))
	for _, item := range list {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name, ok := entry["name"].(string)
		if !ok || name == "" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ","), true
}
