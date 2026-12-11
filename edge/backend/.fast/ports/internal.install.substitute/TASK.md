# Port `internal.install.substitute` to Rust

You're in a Rust crate fast-anything generated for this: `/home/runner/work/ks-panel/ks-panel/edge/backend/.fast/ports/internal.install.substitute`.
Write `substitute` in `src/port.rs` so it behaves **exactly** like the Go below, and runs fast.
`src/lib.rs` is generated glue (JSON in, JSON out through a C entry point): don't edit it.
Only edit files in this folder. Don't touch the Go project.

## The original (internal/install/engine.go:608)

```go
func substitute(v string, env map[string]string) string {
	if env == nil || (!strings.Contains(v, "{{") && !strings.Contains(v, "${") && !strings.Contains(v, "$(")) {
		return v
	}
	for k, val := range env {
		if strings.Contains(v, "{{") {
			v = strings.ReplaceAll(v, "{{"+k+"}}", val)
		}
		if strings.Contains(v, "${") {
			v = strings.ReplaceAll(v, "${"+k+"}", val)
		}
		if strings.Contains(v, "$(") {
			v = strings.ReplaceAll(v, "$("+k+")", val)
		}
	}
	return v
}
```

## Real calls

fast-anything recorded 8 real calls (out of 10 while the app ran). Arguments arrive as JSON. A few:

```
substitute("run --flag={{VAR_0}} --path=${VAR_0} --arg=$(VAR_0) # 0\nrun --flag={{VAR_1}} --path=${VAR_1} --a…  ->  "run --flag=vvvvvvvvvvvvvvvv0 --path=vvvvvvvvvvvvvvvv0 --ar…
substitute("run --flag={{VAR_0}} --path=${VAR_0} --arg=$(VAR_0) # 0\nrun --flag={{VAR_1}} --path=${VAR_1} --a…  ->  "run --flag=vvvvvvvvvvvvvvvv0 --path=vvvvvvvvvvvvvvvv0 --ar…
substitute("run --flag={{VAR_0}} --path=${VAR_0} --arg=$(VAR_0) # 0\nrun --flag={{VAR_1}} --path=${VAR_1} --a…  ->  "run --flag=vvvvvvvvvvvvvvvv0 --path=vvvvvvvvvvvvvvvv0 --ar…
substitute("run --flag={{VAR_0}} --path=${VAR_0} --arg=$(VAR_0) # 0\nrun --flag={{VAR_1}} --path=${VAR_1} --a…  ->  "run --flag=vvvvvvvvvvvvvvvv0 --path=vvvvvvvvvvvvvvvv0 --ar…
substitute("run --flag={{VAR_0}} --path=${VAR_0} --arg=$(VAR_0) # 0\nrun --flag={{VAR_1}} --path=${VAR_1} --a…  ->  "run --flag=vvvvvvvvvvvvvvvv0 --path=vvvvvvvvvvvvvvvv0 --ar…
substitute("run --flag={{VAR_0}} --path=${VAR_0} --arg=$(VAR_0) # 0\nrun --flag={{VAR_1}} --path=${VAR_1} --a…  ->  "run --flag=vvvvvvvvvvvvvvvv0 --path=vvvvvvvvvvvvvvvv0 --ar…
substitute("run --flag={{VAR_0}} --path=${VAR_0} --arg=$(VAR_0) # 0\nrun --flag={{VAR_1}} --path=${VAR_1} --a…  ->  "run --flag=vvvvvvvvvvvvvvvv0 --path=vvvvvvvvvvvvvvvv0 --ar…
substitute("run --flag={{VAR_0}} --path=${VAR_0} --arg=$(VAR_0) # 0\nrun --flag={{VAR_1}} --path=${VAR_1} --a…  ->  "run --flag=vvvvvvvvvvvvvvvv0 --path=vvvvvvvvvvvvvvvv0 --ar…
```

2 more recorded calls are held out: verify checks them too and reports a mismatch there without the values.

## Rules

- Same result for every input, edge cases included: empty input, zero, negatives, non-ASCII text, very long input. verify tests these too.
- Floats must match within 1e-9 of their size (or of the largest value in the same array), and zeros keep their sign: -0.0 is not 0.0. Keep the same order of float operations.
- `.sum()` of an empty float iterator is -0.0 in Rust: start float sums with `fold(0.0, |a, x| a + x)`.
- Go `int` is `i64` and wraps on overflow: use `wrapping_*` where the original can overflow.
- Go strings are UTF-8 bytes: `len(s)` and `s[i]` are bytes, `for _, r := range s` and `[]rune(s)` are characters. Do the same in Rust.
- A nil slice or map arrives (and may be returned) as an empty Vec or HashMap: fast-anything treats them as equal.
- Map iteration order is random in Go: return results in the order the original does when it's deterministic.
- A function returning (T, error): return `Err(message)` where it returns a non-nil error (its message is `err.Error()`); enabled, Go gets `errors.New(message)` back, so callers comparing against sentinel errors (`err == io.EOF`, `errors.Is`) won't match.
- Return `Err(message)` where the original would fail.
- Make it fast: no needless allocation, borrow, `with_capacity`, fast paths for common cases. Threads are fine if the result is the same.
- Keep the function name.

## Check

Run `cargo check` here. Then fast-anything builds the crate in release mode and replays all recorded calls against it
(`fast-anything verify internal.install.substitute`).
