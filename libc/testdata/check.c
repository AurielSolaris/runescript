#define _GNU_SOURCE
#include "rune.h"
#include <errno.h>

// Exercise the complete platform surface, including opaque Windows handles.
int main(int argc, char **argv) {
    unsigned char data[320], copy[320];
    if (argc != 2) return 1;
    for (size_t n = 0; n <= 256; n++) {
        for (size_t off = 0; off < 32; off++) {
            unsigned char *a = data + off, *b = copy + 31 - off;
            rune_memset(a, 0x80, n+1);
            rune_memset(b, 0x42, n+1);
            rune_memcpy(b, a, n);
            if (b[n] != 0x42 || rune_memcmp(a,b,n) || rune_memchr(b,0x42,n)) return 2;
            if (rune_memchr(b,0x142,n+1) != b+n || rune_memcmp(a,b,n+1) <= 0) return 3;
            if (n) {
                b[n/2] = 0xff;
                if (rune_memcmp(a,b,n+1) >= 0 || rune_memchr(b,255,n) != b+n/2) return 4;
            }
        }
    }
    const char *s = "abcde";
    if (rune_strlen(s)!=5 || rune_strchr(s,0)!=s+5 || rune_strpbrk(s,"dc")!=s+2 ||
        rune_strchr(s,'x') || rune_strpbrk(s,"")) return 5;
    int64_t result;
    if (rune_parse_i64((const unsigned char *)"-9223372036854775808",20,&result) || result != INT64_MIN ||
        rune_parse_i64((const unsigned char *)"9223372036854775808",19,&result) != RUNE_RANGE ||
        rune_parse_i64((const unsigned char *)"9223372036854775808X",20,&result) != RUNE_SYNTAX ||
        rune_parse_i64((const unsigned char *)"1\0",2,&result) != RUNE_SYNTAX) return 11;
    if (rune_sleep_ms(1)) return 12;
    rune_file f = rune_open_read(argv[1]);
    if (f == RUNE_INVALID) return 6;
    if (rune_read(f,data,3)!=3 || rune_memcmp(data,"abc",3)) return 7;
    if (rune_read(f,data,1)!=0 || rune_close(f)) return 8;
    if (rune_write(RUNE_STDOUT,data,3)!=3) return 9;
    if (rune_open_read("")!=RUNE_INVALID || !errno) return 10;
    return 0;
}
