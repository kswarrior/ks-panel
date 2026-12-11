# Local Development (Edge)

```bash
cd edge/backend
bash scripts/build-rust.sh
CGO_ENABLED=1 go build ./...
CGO_ENABLED=1 go test ./...
# run
./ksedge launch --config config.toml
# or
CGO_ENABLED=1 go run ./cmd/ksedge launch
```

Default listen port 4040, heartbeat to http://localhost:5050.

Tests: `CGO_ENABLED=1 go test ./...` in edge/backend. Config tests in
`internal/config/config_test.go`; Rust FFI differential tests in `internal/rustffi`.
