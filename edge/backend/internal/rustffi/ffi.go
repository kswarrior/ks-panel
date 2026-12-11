// Package rustffi exposes the Rust implementations linked into ksedge.
package rustffi

/*
#cgo CFLAGS: -O2
#cgo LDFLAGS: ${SRCDIR}/../../rust/ksedge-ffi/target/release/libksedge_ffi.a -ldl -lpthread -lm
#include <stdint.h>
#include <stddef.h>

typedef struct {
	const uint8_t *key;
	size_t key_len;
	const uint8_t *val;
	size_t val_len;
} ks_entry;

int64_t ks_parse_tar_list_total(const uint8_t *ptr, size_t len);
int32_t ks_normalize_json(const uint8_t *ptr, size_t len, size_t *out_start, size_t *out_len);
uint8_t *ks_substitute(const uint8_t *v, size_t v_len, const ks_entry *entries, size_t n_entries, size_t *out_len, int32_t *out_changed);
void ks_free(uint8_t *ptr, size_t len);
*/
import "C"

import (
	"strings"
	"unsafe"
)

//go:generate bash ../../scripts/build-rust.sh

func dataOf(s string) *C.uint8_t {
	if len(s) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(unsafe.StringData(s)))
}

// ParseTarListTotal mirrors internal/pageaction.parseTarListTotal.
func ParseTarListTotal(raw string) int64 {
	return int64(C.ks_parse_tar_list_total(dataOf(raw), C.size_t(len(raw))))
}

// NormalizeJSON mirrors internal/drivers.normalizeJSON.
func NormalizeJSON(s string) string {
	if s == "" {
		return ""
	}
	var start, n C.size_t
	if C.ks_normalize_json(dataOf(s), C.size_t(len(s)), &start, &n) == 0 {
		return ""
	}
	return s[int(start) : int(start+n)]
}

// Substitute mirrors internal/install.substitute.
func Substitute(v string, env map[string]string) string {
	if len(env) == 0 || (!strings.Contains(v, "{{") && !strings.Contains(v, "${") && !strings.Contains(v, "$(")) {
		return v
	}
	entries := make([]C.ks_entry, 0, len(env))
	for k, val := range env {
		entries = append(entries, C.ks_entry{
			key:     dataOf(k),
			key_len: C.size_t(len(k)),
			val:     dataOf(val),
			val_len: C.size_t(len(val)),
		})
	}
	var outLen C.size_t
	var changed C.int32_t
	ptr := C.ks_substitute(
		dataOf(v), C.size_t(len(v)),
		&entries[0], C.size_t(len(entries)),
		&outLen, &changed,
	)
	if changed == 0 {
		return v
	}
	defer C.ks_free(ptr, outLen)
	if outLen == 0 {
		return ""
	}
	return C.GoStringN((*C.char)(unsafe.Pointer(ptr)), C.int(outLen))
}
