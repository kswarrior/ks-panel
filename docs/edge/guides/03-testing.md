# Testing (Edge)

```bash
cd edge/backend
bash scripts/build-rust.sh
CGO_ENABLED=1 go build ./...
CGO_ENABLED=1 go test ./...
```
Includes config tests, hostfiles tests, stream tests, pageaction tests, update tests,
supervise tests, and Rust FFI differential tests. Run update.sh before tests if binaries
changed. Final: rebuild.sh.
