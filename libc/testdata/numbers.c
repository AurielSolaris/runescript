#define _GNU_SOURCE
#include "rune.h"
#include <stdio.h>
#include <inttypes.h>
#include <string.h>

int main(void) {
    char line[4096], out[RUNE_NUMBER_CAP];
    while (fgets(line, sizeof(line), stdin)) {
        size_t n = strlen(line);
        if (n < 2 || line[n - 1] != '\n') return 2;
        line[--n] = 0;
        if (line[0] == 'p') {
            double x;
            if (rune_parse_f64((unsigned char *)line + 1, n - 1, &x) != RUNE_OK) {
                puts("invalid");
                continue;
            }
            uint64_t bits;
            rune_memcpy(&bits, &x, 8);
            printf("%016" PRIx64 "\n", bits);
        } else {
            uint64_t raw;
            if (sscanf(line + 1, "%" SCNx64, &raw) != 1) return 3;
            size_t len = line[0] == 'i'
                             ? rune_format_i64(out, (int64_t)raw)
                             : rune_format_float(out, rune_from_bits(raw), line[0] == 's' ? 32 : 64);
            if (len >= sizeof(out) || len != strlen(out)) return 4;
            puts(out);
        }
    }
    return 0;
}
