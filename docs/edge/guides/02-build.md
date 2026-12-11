# Build (Edge)

Built by `rebuild.sh` → `release/ksedge` (+ checksums + version.json). The edge links
a static Rust library, so `cargo` is required; `rebuild.sh` builds it from
`edge/backend/native/ksedge/` via `edge/backend/scripts/build-rust.sh` and produces a
static linux/amd64 binary.

Manual build:
```bash
cd edge/backend
bash scripts/build-rust.sh
CGO_ENABLED=1 go build -tags netgo,osusergo \
  -ldflags "-linkmode external -extldflags '-static'" \
  -o ../../release/ksedge ./cmd/ksedge
```
Final gate: `bash rebuild.sh` (builds frontend + syncs + Go builds). Never hand-edit release/.
