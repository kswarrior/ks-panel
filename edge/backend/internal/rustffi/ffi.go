// Package rustffi exposes the Rust implementations linked into ksedge.
package rustffi

/*
#cgo CFLAGS: -O2
#cgo LDFLAGS: ${SRCDIR}/../../rust/ksedge-ffi/target/release/libksedge_ffi.a -ldl -lpthread -lm
#include <stdint.h>
#include <stddef.h>

int64_t ks_parse_tar_list_total(const uint8_t *ptr, size_t len);
int32_t ks_normalize_json(const uint8_t *ptr, size_t len, size_t *out_start, size_t *out_len);
uint8_t *ks_substitute(const uint8_t *v, size_t v_len, const uint8_t *blob, size_t blob_len, size_t n_entries, size_t *out_len, int32_t *out_changed);
void ks_free(uint8_t *ptr, size_t len);
*/
import "C"

import (
	"encoding/binary"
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

func bytesOf(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(b)))
}

func encodeEnv(env map[string]string) ([]byte, int) {
	size := 0
	for k, val := range env {
		size += 8 + len(k) + len(val)
	}
	blob := make([]byte, 0, size)
	var hdr [4]byte
	for k, val := range env {
		binary.LittleEndian.PutUint32(hdr[:], uint32(len(k)))
		blob = append(blob, hdr[:]...)
		blob = append(blob, k...)
		binary.LittleEndian.PutUint32(hdr[:], uint32(len(val)))
		blob = append(blob, hdr[:]...)
		blob = append(blob, val...)
	}
	return blob, len(env)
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
	return s[int(start):int(start+n)]
}

// Substitute mirrors internal/install.substitute.
func Substitute(v string, env map[string]string) string {
	if len(env) == 0 || (!strings.Contains(v, "{{") && !strings.Contains(v, "${") && !strings.Contains(v, "$(")) {
		return v
	}
	blob, n := encodeEnv(env)
	var outLen C.size_t
	var changed C.int32_t
	ptr := C.ks_substitute(
		dataOf(v), C.size_t(len(v)),
		bytesOf(blob), C.size_t(len(blob)), C.size_t(n),
		&outLen, &changed,
	)
	if changed == 0 {
		return v
	}
	defer C.ks_free(ptr, outLen)
	if outLen == 0 {
		return ""
	}
	return strings.Clone(unsafe.String((*byte)(unsafe.Pointer(ptr)), int(outLen)))
}
