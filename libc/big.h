#pragma once
#include <stdint.h>

// Exact decimal conversion needs at most 10^1123 (3731 bits) plus
// normalization and one guard bit. No heap or locale state is involved.
typedef struct {
    unsigned used;
    uint32_t word[128];
} rune_big;

static inline void rune_big_set(rune_big *x, uint64_t v) {
    x->word[0] = (uint32_t)v;
    x->word[1] = (uint32_t)(v >> 32);
    x->used = x->word[1] ? 2 : 1;
}

static inline void rune_big_mul_add(rune_big *x, uint32_t factor, uint32_t carry) {
    for (unsigned i = 0; i < x->used; i++) {
        uint64_t v = (uint64_t)x->word[i] * factor + carry;
        x->word[i] = (uint32_t)v;
        carry = v >> 32;
    }
    if (carry) {
        if (x->used == 128) __builtin_trap();
        x->word[x->used++] = carry;
    }
}

static inline void rune_big_shift(rune_big *x, unsigned bits) {
    while (bits >= 31) {
        rune_big_mul_add(x, 1u << 31, 0);
        bits -= 31;
    }
    if (bits) rune_big_mul_add(x, 1u << bits, 0);
}

static inline void rune_big_pow10(rune_big *x, unsigned n) {
    static const uint32_t powers[] = {1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000};
    while (n >= 9) {
        rune_big_mul_add(x, 1000000000, 0);
        n -= 9;
    }
    if (n) rune_big_mul_add(x, powers[n], 0);
}

static inline int rune_big_bits(const rune_big *x) {
    return (int)x->used * 32 - __builtin_clz(x->word[x->used - 1]);
}

static inline int rune_big_cmp(const rune_big *a, const rune_big *b) {
    if (a->used != b->used) return a->used > b->used ? 1 : -1;
    for (unsigned i = a->used; i-- > 0;)
        if (a->word[i] != b->word[i]) return a->word[i] > b->word[i] ? 1 : -1;
    return 0;
}

// Requires a >= b.
static inline void rune_big_sub(rune_big *a, const rune_big *b) {
    uint64_t borrow = 0;
    for (unsigned i = 0; i < a->used; i++) {
        uint64_t v = (uint64_t)a->word[i] - (i < b->used ? b->word[i] : 0) - borrow;
        a->word[i] = (uint32_t)v;
        borrow = v >> 63;
    }
    while (a->used > 1 && !a->word[a->used - 1]) a->used--;
}
