# Edge — Snapshot, Install, Inspect, Ports

**Source:** `internal/snapshot/`, `internal/install/`, `internal/inspect/`, `internal/ports/`

## Snapshot (`internal/snapshot/handler.go`)
Driver-managed snapshots via `Driver.Snapshot(ctx, name, action, snapName, snapType, location)`.
Actions: create/restore/delete. Returns `(ref, size, error)`.

## Install (`internal/install/`)
Template deploy engine: `template.spec → instance.config`.
- `engine.go` + `handler.go` + `stream.go`: substitute env, live install streaming.
- `compile_test.go`, `engine_live_test.go`, `stream_test.go`, `substitute_test.go`.

## Inspect (`internal/inspect/inspect.go`)
Live processes, metrics, ports, info via `Driver.Runner(ctx, name)` → raw JSON blobs.
Panel caches verbatim in `instance_live_state`; SPA decodes.

## Ports (`internal/ports/`)
Port allocation reconciliation via `Driver.UpdatePorts(ctx, name, allocs)`.
Docker recreates container with new `-p` flags when running; stopped/missing = no-op.
