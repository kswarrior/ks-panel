# Edge — Tunnel, Health, Update, Version, Apps, CLI

**Source:** `internal/tunnel/`, `internal/health/`, `internal/update/`, `internal/version/`, `internal/appsvc/`, `internal/cli/`

## Tunnel (`internal/tunnel/client.go`)
WSS reverse tunnel: edge dials panel; panel multiplexes RPCs back without dialing edge directly.
One-time config bootstrap via WSS config token (`/api/edge/config`).

## Health (`internal/health/`)
`/health` liveness endpoint for inbound probes.

## Update & Version (`internal/update/`, `internal/version/`)
Self-update + version stamp. Binary includes `Version`, `Commit`, `BuildDate` via ldflags.

## Apps (`internal/appsvc/`)
Stack appsvc (Phase-0 catalog lifecycle).

## CLI (`internal/cli/`)
Edge CLI commands (`config`, etc.). Entry: `cmd/ksedge/main.go` (thin shim → `internal/cli`).
