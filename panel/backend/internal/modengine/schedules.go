package modengine

// schedules.go — manifest-declared cron schedules (M12).
//
// A v2 mod may declare `schedules: [{name, cron, handler, timezone?}]` in its
// manifest. While the mod is active the panel scheduler asks the engine which
// schedules are due once a minute; the engine advances each schedule's
// in-memory next-run state and invokes the exported backend entrypoint function
// named by `handler` under the same per-call timeout the hook dispatcher uses.
//
// Schedules are intentionally NOT persisted: they die with the runtime on
// deactivate / engine disable and the script re-registers them on the next
// activation. That keeps the manifest the single source of truth and avoids a
// DB table for what is pure runtime state.

import (
	"fmt"
	"sort"
	"time"

	"github.com/example/kspanel/internal/cron"
	"github.com/example/kspanel/internal/models"
)

// RegisteredSchedule is one active mod's cron schedule as surfaced to the
// admin diagnostics endpoint. NextRun is the next due instant (UTC) or nil
// when the expression can never fire.
type RegisteredSchedule struct {
	Mod      string     `json:"mod"`
	ModID    int64      `json:"mod_id"`
	Name     string     `json:"name"`
	Cron     string     `json:"cron"`
	Handler  string     `json:"handler"`
	Timezone string     `json:"timezone,omitempty"`
	NextRun  *time.Time `json:"next_run,omitempty"`
}

// scheduleState is the per-activation schedule record. next/handler are only
// read or written under e.mu (handler is immutable after activation).
type scheduleState struct {
	def     models.ModScheduleDefinition
	sched   *cron.Schedule
	loc     *time.Location
	next    time.Time
	handler eventHandler
}

// buildSchedules compiles the manifest's schedule declarations for one
// activation. Invalid entries (already rejected at upload) are skipped with a
// diagnostic instead of failing activation — Error Isolation applies to
// schedules too.
func (e *ModEngine) buildSchedules(mod *models.Mod, man models.ModManifest, rt JSRuntime) []*scheduleState {
	if len(man.Schedules) == 0 {
		return nil
	}
	now := time.Now()
	parked := RunningMode == "noop" && len(man.Schedules) > 0
	if parked {
		e.AppendLog(mod.Slug, "warn", "schedules parked: JS runtime is noop (build with -tags modengine_goja to execute them)")
	}
	out := make([]*scheduleState, 0, len(man.Schedules))
	for _, def := range man.Schedules {
		sched, err := cron.Parse(def.Cron)
		if err != nil {
			e.AppendLog(mod.Slug, "error", fmt.Sprintf("schedule %q skipped: %v", def.Name, err))
			continue
		}
		loc, err := cron.ResolveLocation(def.Timezone)
		if err != nil {
			e.AppendLog(mod.Slug, "error", fmt.Sprintf("schedule %q skipped: %v", def.Name, err))
			continue
		}
		st := &scheduleState{def: def, sched: sched, loc: loc}
		if !parked {
			if h, ok := rt.ResolveHook(def.Handler); ok {
				st.handler = wrapHandlerWithTimeout(e.startCtx, h)
			} else {
				e.AppendLog(mod.Slug, "warn", fmt.Sprintf("schedule %q: handler %q not exported", def.Name, def.Handler))
			}
		}
		st.next = sched.Next(now.In(loc))
		out = append(out, st)
	}
	return out
}

// RunDueSchedules advances every due schedule and invokes its handler. It is
// called from the panel scheduler's one-minute sweep. Returns the number of
// handlers invoked; schedules whose runtime has no matching export are still
// advanced so they don't re-fire in a tight catch-up loop.
func (e *ModEngine) RunDueSchedules(now time.Time) int {
	type dueCall struct {
		slug    string
		name    string
		handler eventHandler
		payload map[string]any
	}
	var due []dueCall

	e.mu.Lock()
	for _, entry := range e.entries {
		for _, sc := range entry.schedules {
			if sc.next.IsZero() || now.Before(sc.next) {
				continue
			}
			scheduled := sc.next
			// Advance BEFORE dispatch so a slow handler can never make the
			// same slot fire twice.
			sc.next = sc.sched.Next(now.In(sc.loc))
			if sc.handler == nil {
				continue
			}
			due = append(due, dueCall{
				slug:    entry.slug,
				name:    sc.def.Name,
				handler: sc.handler,
				payload: map[string]any{
					"schedule":     sc.def.Name,
					"cron":         sc.def.Cron,
					"scheduled_at": scheduled.UTC().Format(time.RFC3339),
				},
			})
		}
	}
	e.mu.Unlock()

	for _, call := range due {
		e.AppendLog(call.slug, "info", fmt.Sprintf("schedule %q fired", call.name))
		call.handler(e.startCtx, call.payload)
	}
	return len(due)
}

// ActiveSchedules returns a deterministic snapshot of every active mod's
// declared schedules for the diagnostics/admin endpoints.
func (e *ModEngine) ActiveSchedules() []RegisteredSchedule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var out []RegisteredSchedule
	for _, entry := range e.entries {
		for _, sc := range entry.schedules {
			rs := RegisteredSchedule{
				Mod:      entry.slug,
				ModID:    entry.modID,
				Name:     sc.def.Name,
				Cron:     sc.def.Cron,
				Handler:  sc.def.Handler,
				Timezone: sc.def.Timezone,
			}
			if !sc.next.IsZero() {
				next := sc.next
				rs.NextRun = &next
			}
			out = append(out, rs)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Mod != out[j].Mod {
			return out[i].Mod < out[j].Mod
		}
		return out[i].Name < out[j].Name
	})
	return out
}
