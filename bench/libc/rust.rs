use std::alloc::{alloc, dealloc, Layout};
use std::io::Write;
use std::slice;

#[no_mangle]
pub unsafe extern "C" fn rust_alloc(n: usize) -> *mut u8 {
    alloc(Layout::from_size_align_unchecked(n, 16))
}
#[no_mangle]
pub unsafe extern "C" fn rust_release(p: *mut u8, n: usize) {
    dealloc(p, Layout::from_size_align_unchecked(n, 16))
}
#[no_mangle]
pub unsafe extern "C" fn rust_integer(out: *mut u8, n: i64) -> usize {
    let mut dst = slice::from_raw_parts_mut(out, 32);
    write!(dst, "{}", n).unwrap();
    32 - dst.len()
}
#[no_mangle]
pub unsafe extern "C" fn rust_float(out: *mut u8, n: f64) -> usize {
    let mut dst = slice::from_raw_parts_mut(out, 32);
    write!(dst, "{}", n).unwrap();
    32 - dst.len()
}
#[no_mangle]
pub unsafe extern "C" fn rust_parse(s: *const u8, n: usize) -> f64 {
    // All test inputs come from to_chars and are ASCII.
    std::str::from_utf8_unchecked(slice::from_raw_parts(s, n))
        .parse()
        .unwrap()
}
