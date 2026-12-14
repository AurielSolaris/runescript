#define _GNU_SOURCE
#include "libc/rune.h"

void *rs_alloc(size_t n) { return rune_malloc(n); }
void rs_release(void *p, size_t n) {
    (void)n;
    rune_free(p);
}
size_t rs_integer(char *out, int64_t n) { return rune_format_i64(out, n); }
size_t rs_float(char *out, double n) { return rune_format_float(out, n, 64); }
double rs_parse(const char *s, size_t n) {
    double x;
    if (rune_parse_f64((const unsigned char *)s, n, &x) != RUNE_OK) __builtin_trap();
    return x;
}
