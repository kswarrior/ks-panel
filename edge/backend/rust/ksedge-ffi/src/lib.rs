mod normalize_json;
mod parse_tar;
mod substitute;

use std::slice;

unsafe fn bytes<'a>(ptr: *const u8, len: usize) -> &'a [u8] {
    if len == 0 {
        &[]
    } else {
        slice::from_raw_parts(ptr, len)
    }
}

#[no_mangle]
pub unsafe extern "C" fn ks_parse_tar_list_total(ptr: *const u8, len: usize) -> i64 {
    parse_tar::parse_tar_list_total(bytes(ptr, len))
}

#[no_mangle]
pub unsafe extern "C" fn ks_normalize_json(
    ptr: *const u8,
    len: usize,
    out_start: *mut usize,
    out_len: *mut usize,
) -> i32 {
    match normalize_json::normalize_json_bounds(bytes(ptr, len)) {
        Some((start, n)) => {
            *out_start = start;
            *out_len = n;
            1
        }
        None => {
            *out_start = 0;
            *out_len = 0;
            0
        }
    }
}

/// `blob` is a sequence of little-endian u32 key_len, key bytes, u32 val_len,
/// val bytes, repeated `n_entries` times. Length prefixes keep the ABI free of
/// Go pointers inside a Go-owned struct.
#[no_mangle]
pub unsafe extern "C" fn ks_substitute(
    v: *const u8,
    v_len: usize,
    blob: *const u8,
    blob_len: usize,
    n_entries: usize,
    out_len: *mut usize,
    out_changed: *mut i32,
) -> *mut u8 {
    *out_len = 0;
    *out_changed = 0;
    let blob = bytes(blob, blob_len);
    let mut refs: Vec<(&[u8], &[u8])> = Vec::with_capacity(n_entries);
    let mut pos = 0usize;
    for _ in 0..n_entries {
        if pos + 4 > blob.len() {
            return std::ptr::null_mut();
        }
        let klen = u32::from_le_bytes(blob[pos..pos + 4].try_into().unwrap()) as usize;
        pos += 4;
        if pos + klen + 4 > blob.len() {
            return std::ptr::null_mut();
        }
        let key = &blob[pos..pos + klen];
        pos += klen;
        let vlen = u32::from_le_bytes(blob[pos..pos + 4].try_into().unwrap()) as usize;
        pos += 4;
        if pos + vlen > blob.len() {
            return std::ptr::null_mut();
        }
        let val = &blob[pos..pos + vlen];
        pos += vlen;
        refs.push((key, val));
    }
    match substitute::substitute_parts(bytes(v, v_len), &refs) {
        substitute::ResultParts::Unchanged => std::ptr::null_mut(),
        substitute::ResultParts::Changed(out) => {
            let boxed = out.into_boxed_slice();
            *out_len = boxed.len();
            *out_changed = 1;
            Box::into_raw(boxed) as *mut u8
        }
    }
}

#[no_mangle]
pub unsafe extern "C" fn ks_free(ptr: *mut u8, len: usize) {
    if !ptr.is_null() {
        drop(Box::from_raw(slice::from_raw_parts_mut(ptr, len)));
    }
}
