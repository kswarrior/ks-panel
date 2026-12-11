# Edge — Lifecycle

**Source:** `edge/backend/internal/lifecycle/lifecycle.go`

## Handler
`POST` authenticated by shared token (constant-time compare against `config.Token`). Actions: deploy/start/stop/kill/status/destroy. Each call wrapped in a 5-minute timeout. Returns `200 + {ok, external_id, status, error}` — uniform body shape so the panel inspects `OK` first, not the status code.

## Dispatch
`dispatch(ctx, drv, req)` picks driver method based on `Action`:
- `deploy` → `d.Deploy(ctx, name, config)`
- `start` → `d.Start(ctx, name)`
- `stop` → `d.Stop(ctx, name)`
- `kill` → `d.Kill(ctx, name)`
- `status` → `d.Status(ctx, name)`
- `destroy` → `d.Destroy(ctx, name)`

## Auth
Exactly one valid origin: the panel. No capability scoping beyond "knows the token".
