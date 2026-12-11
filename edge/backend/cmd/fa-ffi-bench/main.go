package main

/*
#cgo CFLAGS: -O2
#cgo LDFLAGS: /tmp/opencode/ksedge-ffi-bench/target/release/libksedge_ffi_bench.a -ldl -lpthread -lm
#include <stdint.h>
#include <stddef.h>
int64_t ks_parse_tar(const uint8_t *ptr, size_t len);
int32_t ks_normalize(const uint8_t *ptr, size_t len, size_t *out_start, size_t *out_len);
*/
import "C"

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"time"
	"unsafe"

	"github.com/example/ksedge/internal/drivers"
	"github.com/example/ksedge/internal/pageaction"
)

type rec struct {
	Args []json.RawMessage `json:"args"`
}

func load(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var r rec
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			panic(err)
		}
		if len(r.Args) == 0 {
			continue
		}
		var s string
		if err := json.Unmarshal(r.Args[0], &s); err != nil {
			panic(err)
		}
		out = append(out, s)
	}
	if err := sc.Err(); err != nil {
		panic(err)
	}
	return out
}

func bytesOf(s string) unsafe.Pointer {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Pointer(unsafe.StringData(s))
}

func cTar(s string) int64 {
	return int64(C.ks_parse_tar((*C.uint8_t)(bytesOf(s)), C.size_t(len(s))))
}

func cNormalize(s string) (int, bool) {
	var start, n C.size_t
	ok := C.ks_normalize((*C.uint8_t)(bytesOf(s)), C.size_t(len(s)), &start, &n) != 0
	return int(start) + int(n), ok
}

func main() {
	tarIn := load(".fast/ports/internal.pageaction.parseTarListTotal/recordings.jsonl")
	jsonIn := load(".fast/ports/internal.drivers.normalizeJSON/recordings.jsonl")
	fmt.Printf("inputs: tar=%d json=%d\n", len(tarIn), len(jsonIn))

	for i, s := range tarIn {
		g, r := pageaction.FAWorkloadParseTarListTotal(s), cTar(s)
		if g != r {
			panic(fmt.Sprintf("tar mismatch %d: go=%d rust=%d", i, g, r))
		}
	}
	for i, s := range jsonIn {
		g := drivers.FAWorkloadNormalizeJSON(s)
		end, ok := cNormalize(s)
		var r string
		if ok {
			r = s[:end]
		}
		if g != r {
			panic(fmt.Sprintf("json mismatch %d: go=%q rust=%q", i, g, r))
		}
	}
	fmt.Println("results match")

	tarBytes, jsonBytes := 0, 0
	for _, s := range tarIn {
		tarBytes += len(s)
	}
	for _, s := range jsonIn {
		jsonBytes += len(s)
	}

	timeIt := func(name string, rounds int, bytes int, fn func()) {
		fn()
		best := time.Duration(1<<63 - 1)
		for r := 0; r < rounds; r++ {
			t0 := time.Now()
			fn()
			if d := time.Since(t0); d < best {
				best = d
			}
		}
		perCall := best / time.Duration(rounds)
		calls := rounds
		fmt.Printf("%-18s %8.2f ms total  %9.3f ms/call  %7.1f MB/s\n", name, float64(best)/1e6, float64(perCall)/1e6, float64(bytes*calls)/best.Seconds()/1e6)
	}

	timeIt("tar Go", 3, tarBytes, func() {
		for _, s := range tarIn {
			_ = pageaction.FAWorkloadParseTarListTotal(s)
		}
	})
	timeIt("tar Rust FFI", 3, tarBytes, func() {
		for _, s := range tarIn {
			_ = cTar(s)
		}
	})
	timeIt("json Go", 3, jsonBytes, func() {
		for _, s := range jsonIn {
			_ = drivers.FAWorkloadNormalizeJSON(s)
		}
	})
	timeIt("json Rust FFI", 3, jsonBytes, func() {
		for _, s := range jsonIn {
			_, _ = cNormalize(s)
		}
	})
}
