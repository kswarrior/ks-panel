// Package execcancel tracks in-flight one-shot executions on the edge so the
// panel can cancel them by run key. The panel enqueues a durable run, the edge
// handler registers its context cancel function under that key, and a
// subsequent /api/edge/exec-cancel RPC cancels the child process through the
// driver's context-aware Exec. This is what turns the UI Cancel button into a
// real process cancellation instead of a database-only flag.
package execcancel

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Registry maps run keys to their active cancellation callbacks.
type Registry struct {
	mu     sync.Mutex
	active map[string]*entry
}

type entry struct {
	cancel    func()
	startedAt time.Time
}

// Global is the process-wide registry used by execrpc/hostexec.
var Global = NewRegistry()

// NewRegistry returns an empty registry (tests use their own).
func NewRegistry() *Registry {
	return &Registry{active: make(map[string]*entry)}
}

// Register installs a cancel function for key and returns an unregister
// function. An empty key is a no-op (legacy callers without run keys).
func (r *Registry) Register(key string, cancel func()) func() {
	if key == "" || cancel == nil {
		return func() {}
	}
	e := &entry{cancel: cancel, startedAt: time.Now()}
	r.mu.Lock()
	r.active[key] = e
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		// Only remove our own registration; a retried run can reuse the key
		// and must not be unregistered by the previous attempt's cleanup.
		if cur, ok := r.active[key]; ok && cur == e {
			delete(r.active, key)
		}
		r.mu.Unlock()
	}
}

// Cancel invokes the cancel callback for key. Returns false when no such
// execution is active (already finished / never seen).
func (r *Registry) Cancel(key string) bool {
	r.mu.Lock()
	e, ok := r.active[key]
	r.mu.Unlock()
	if !ok {
		return false
	}
	e.cancel()
	return true
}

// Active reports whether key is currently running and how long it has been.
func (r *Registry) Active(key string) (bool, time.Duration) {
	r.mu.Lock()
	e, ok := r.active[key]
	r.mu.Unlock()
	if !ok {
		return false, 0
	}
	return true, time.Since(e.startedAt)
}

// Keys returns a snapshot of active keys (diagnostics/tests).
func (r *Registry) Keys() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.active))
	for k := range r.active {
		out = append(out, k)
	}
	return out
}

// CancelRequest is the POST body for /api/edge/exec-cancel and exec-status.
type CancelRequest struct {
	Token  string `json:"token"`
	RunKey string `json:"run_key"`
}

// CancelResponse reports whether an execution was found and cancelled.
type CancelResponse struct {
	OK      bool   `json:"ok"`
	Active  bool   `json:"active"`
	Message string `json:"message,omitempty"`
}

// Handler serves both cancel and status probes. Status is a POST too (keeps
// the token out of URLs/logs).
func (r *Registry) Handler(token string, statusOnly bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body CancelRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<20))
		if err := dec.Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, CancelResponse{OK: false, Message: "invalid payload"})
			return
		}
		if token == "" || subtle.ConstantTimeCompare([]byte(body.Token), []byte(token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, CancelResponse{OK: false, Message: "invalid token"})
			return
		}
		if body.RunKey == "" {
			writeJSON(w, http.StatusBadRequest, CancelResponse{OK: false, Message: "run_key is required"})
			return
		}
		active, _ := r.Active(body.RunKey)
		if statusOnly {
			writeJSON(w, http.StatusOK, CancelResponse{OK: true, Active: active})
			return
		}
		if !active {
			writeJSON(w, http.StatusOK, CancelResponse{OK: true, Active: false, Message: "execution is not running"})
			return
		}
		r.Cancel(body.RunKey)
		writeJSON(w, http.StatusOK, CancelResponse{OK: true, Active: true, Message: "cancellation signalled"})
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
