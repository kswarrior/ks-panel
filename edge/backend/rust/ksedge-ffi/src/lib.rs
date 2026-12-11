mod normalize_json;
mod parse_tar;
mod substitute;

use std::slice;

#[repr(C)]
pub struct KsEntry {
    pub key: *const u8,
    pub key_len: usize,
    pub val: *const u8,
    pub val_len: usize,
}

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

#[no_mangle]
pub unsafe extern "C" fn ks_substitute(
    v: *const u8,
    v_len: usize,
    entries: *const KsEntry,
    n_entries: usize,
    out_len: *mut usize,
    out_changed: *mut i32,
) -> *mut u8 {
    let mut refs: Vec<(&[u8], &[u8])> = Vec::with_capacity(n_entries);
    for i in 0..n_entries {
        let e = &*entries.add(i);
        refs.push((bytes(e.key, e.key_len), bytes(e.val, e.val_len)));
    }
    *out_len = 0;
    *out_changed = 0;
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
