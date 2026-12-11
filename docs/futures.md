# Futures — Roadmap & planned work

Planned and in-progress directions for KS Panel and KS Edge. Items marked
"Phase-0 / Phase-2" refer to the staged rollout described in the source.

## Panel

- **Applications system deep-dive** (`docs/application.md` historically): bot/service
  template catalog with per-capability grant lifecycle mirroring mods.
- **Stacks Phase-2**: sidecar supervisor + UI/api proxy for stacks
  (`/api/stacks/v1/…` serving already exists in Phase-0).
- **Mod Engine v2**: Goja VM runtime with slots + hooks, typed settings, per-mod
  asset storage, history/rollback, logs.
- **Instance Pages modules (`.kspm`)**: fully functional UI pages with instance
  context, APIs, sockets, and permissions (upload/install/uninstall/serve
  `page.js`/assets).
- **Frontend packages**: custom frontend package install/activate/deactivate/
  remove, mod-provided full-screen pages at `/mods/view/<slug>/<path>`.
- **AI assistant expansion**: provider-key proxy, masked config, chat/stream/
  threads, per-user rate limits, ticket deny/usage.
- **Notifications realtime bell**: WSS push replacing the 20 s poll, with poll
  fallback.
- **Database engine switching**: live sqlite/postgres/mysql switch from admin UI.
- **S3 remote backups**: push/pull via SigV4 (secret never logged).
- **Database hosts manager**: external managed DB servers, sealed credentials,
  backups.

## Edge

- **Rust FFI hot paths** (`native/ksedge/` crate `ksedge-ffi`, linked via
  `internal/rustffi/` cgo wrappers, built by `scripts/build-rust.sh`): used for
  tar list total parsing (`parseTarListTotal`) and other hot paths; built
  linux/amd64 only.
- **Additional hypervisor drivers**: add to `internal/drivers/` (current:
  docker, lxd, kvm, multipass, host).
- **Cancellable async archive jobs**: archive/extract already support sync +
  cancellable async jobs.
- **Host-path fast path** in files handler.

## Cross-cutting

- **Reverse WSS tunnel**: edge dials panel for RPC multiplexing without panel
  dialing edge directly; one-time config bootstrap via WSS config token.
- **Theme/instance-page embed libraries**: `pagelib`/`themelib` synced into the
  binary by `rebuild.sh`; disk read first, embedded fallback second.
- **Stats dashboard** (`release/ks-stats`): separate public-overview fleet
  service; public `/overview` aggregate-only; admin-gated `/map`, `/table`,
  `/panels/:id`; built with `bash stats/rebuild.sh`.

## Versioning

Shared semver in `VERSION`, auto-bumped by `rebuild.sh` (patch unless
`VERSION=` set). Stamped into `release/version.json` plus `kspanel`/`ksedge`
ldflags (`Version`, `Commit`, `BuildDate`).
