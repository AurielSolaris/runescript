#include <runescript/rune.h>
#include <errno.h>

// Exercise the complete platform surface, including opaque Windows handles.
static int check_alloc(void) {
    static void *blocks[4096];
    for (int round = 0; round < 3; round++) {
        for (size_t i = 0; i < 4096; i++) {
            size_t n = 1 + (i * 37) % 257;
            unsigned char *p = rune_malloc(n);
            if (!p || ((uintptr_t)p & 15)) return 13;
            rune_memset(p, i, n);
            blocks[i] = p;
        }
        for (size_t j = 0; j < 4096; j++) {
            size_t i = (j * 1291) % 4096;
            size_t n = 1 + (i * 37) % 257;
            unsigned char *p = rune_realloc(blocks[i], n + 128);
            if (!p) return 14;
            for (size_t k = 0; k < n; k++)
                if (p[k] != (unsigned char)i) return 15;
            rune_free(p);
        }
    }
    if (rune_calloc(SIZE_MAX, 2) || rune_malloc(SIZE_MAX)) return 16;
    unsigned char *p = rune_calloc(4096, 8);
    if (!p || rune_realloc(p, SIZE_MAX)) return 17;
    for (size_t i = 0; i < 32768; i++)
        if (p[i]) return 18;
    rune_free(p);
    p = rune_realloc(NULL, 17);
    if (!p || rune_realloc(p, 0)) return 19;
    rune_free(NULL);
    return 0;
}

int main(int argc, char **argv) {
    int rc = check_alloc();
    if (rc) return rc;
    double number;
    char rendered[RUNE_NUMBER_CAP];
    if (rune_parse_f64((const unsigned char *)"12345678.125", 12, &number) != RUNE_OK ||
        rune_format_float(rendered, number, 64) != 12 || rune_memcmp(rendered, "12345678.125", 12))
        return 21;
    unsigned char data[320], copy[320];
    if (argc != 2) return 1;
    for (size_t n = 0; n <= 256; n++) {
        for (size_t off = 0; off < 32; off++) {
            unsigned char *a = data + off, *b = copy + 31 - off;
            rune_memset(a, 0x80, n + 1);
            rune_memset(b, 0x42, n + 1);
            rune_memcpy(b, a, n);
            if (b[n] != 0x42 || rune_memcmp(a, b, n) || rune_memchr(b, 0x42, n)) return 2;
            if (rune_memchr(b, 0x142, n + 1) != b + n || rune_memcmp(a, b, n + 1) <= 0) return 3;
            if (rune_memprefix(a, b, n + 1) != n || rune_memcount(b, 0x80, n + 1) != n ||
                rune_memcount(b, 0x42, n + 1) != 1) return 22;
            if (n) {
                b[n / 2] = 0xff;
                if (rune_memprefix(a, b, n) != n / 2 || rune_memcount(b, 0x80, n) != n - 1) return 23;
                if (rune_memcmp(a, b, n + 1) >= 0 || rune_memchr(b, 255, n) != b + n / 2) return 4;
            }
        }
    }
    const char *s = "abcde";
    if (rune_strlen(s) != 5 || rune_strchr(s, 0) != s + 5 || rune_strpbrk(s, "dc") != s + 2 ||
        rune_strchr(s, 'x') || rune_strpbrk(s, "") ||
        rune_strnlen(s, 0) != 0 || rune_strnlen(s, 3) != 3 || rune_strnlen(s, 6) != 5)
        return 5;
    char overlap[] = "abcde";
    if (rune_memmove(overlap + 1, overlap, 4) != overlap + 1 ||
        rune_memcmp(overlap, "aabcd", 6) ||
        rune_memmove(overlap, overlap + 1, 4) != overlap ||
        rune_memcmp(overlap, "abcdd", 6))
        return 24;
    int64_t result;
    if (rune_parse_i64((const unsigned char *)"-9223372036854775808", 20, &result) ||
        result != INT64_MIN ||
        rune_parse_i64((const unsigned char *)"9223372036854775808", 19, &result) != RUNE_RANGE ||
        rune_parse_i64((const unsigned char *)"9223372036854775808X", 20, &result) != RUNE_SYNTAX ||
        rune_parse_i64((const unsigned char *)"1\0", 2, &result) != RUNE_SYNTAX)
        return 11;
    if (rune_sleep_ms(1)) return 12;
    rune_file f = rune_open_read(argv[1]);
    if (f == RUNE_INVALID) return 6;
    if (rune_read(f, data, 3) != 3 || rune_memcmp(data, "abc", 3)) return 7;
    if (rune_read(f, data, 1) != 0 || rune_close(f)) return 8;
    if (rune_write(RUNE_STDOUT, data, 3) != 3) return 9;
    if (rune_open_read("") != RUNE_INVALID || !errno) return 10;
    return 0;
}
