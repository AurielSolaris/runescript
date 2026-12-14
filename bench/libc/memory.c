// Both paths take a runtime length. Rotate through 32 unaligned offsets and
// force the compiler to observe the buffer on each iteration.
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include "libc/rune.h"

static unsigned char a[8192], b[8192];
enum { iterations = 1000000, rounds = 9 };

static long long now(void) {
    struct timespec t;
    if (clock_gettime(CLOCK_MONOTONIC, &t)) abort();
    return (long long)t.tv_sec * 1000000000 + t.tv_nsec;
}

#define MEASURE(expr) do { \
    for (unsigned i = 0; i < iterations; i++) { \
        unsigned off = i & 31; \
        __asm__ volatile("" ::: "memory"); \
        sum += (expr); \
    } \
} while (0)

__attribute__((noinline))
static double sample(unsigned op, size_t n) {
    unsigned sum = 0;
    long long start = now();
    switch (op) {
    case 0: MEASURE(((unsigned char *)rune_memcpy(b+off, a+off, n))[n-1]); break;
    case 1: MEASURE(((unsigned char *)memcpy(b+off, a+off, n))[n-1]); break;
    case 2: MEASURE(rune_memcmp(a+off, b+off, n) == 0); break;
    case 3: MEASURE(memcmp(a+off, b+off, n) == 0); break;
    case 4: MEASURE(rune_memchr(a+off, 0, n) == NULL); break;
    case 5: MEASURE(memchr(a+off, 0, n) == NULL); break;
    }
    long long elapsed = now() - start;
    if (sum != iterations) abort();
    return (double)elapsed / iterations;
}

static int order(const void *a, const void *b) {
    double x = *(const double *)a, y = *(const double *)b;
    return (x > y) - (x < y);
}

int main(int argc, char **argv) {
    memset(a, 1, sizeof(a));
    memset(b, 1, sizeof(b));
    puts("bytes,copy_rune,copy_system,equal_rune,equal_system,miss_rune,miss_system");
    for (int i = 1; i < argc; i++) {
        size_t n = strtoul(argv[i], NULL, 10);
        if (!n || n > sizeof(a)-32) return 1;
        double times[6][rounds];
        for (int r = -1; r < rounds; r++) {
            for (int j = 0; j < 6; j++) {
                int op = (j + r + 1) % 6;
                double ns = sample(op, n);
                if (r >= 0) times[op][r] = ns;
            }
        }
        printf("%zu", n);
        for (int op = 0; op < 6; op++) {
            qsort(times[op], rounds, sizeof(double), order);
            printf(",%.2f", times[op][rounds/2]);
        }
        puts("");
    }
}
