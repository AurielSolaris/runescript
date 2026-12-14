#pragma once
#include <stdint.h>
#include <stddef.h>

enum rune_parse_result { RUNE_OK, RUNE_SYNTAX, RUNE_RANGE };

// Consume the entire byte span. A malformed suffix takes precedence over
// range failure, even when the accumulated magnitude already overflowed.
static inline enum rune_parse_result rune_parse_i64(const unsigned char *p, size_t size, int64_t *out) {
    int negative = size && *p == '-';
    size_t i = negative || (size && *p == '+');
    if (i == size)
        return RUNE_SYNTAX;
    uint64_t limit = (uint64_t)INT64_MAX + negative;
    uint64_t n = 0;
    int overflow = 0;
    for (; i < size; i++) {
        unsigned digit = p[i] - '0';
        if (digit > 9)
            return RUNE_SYNTAX;
        if (n > limit / 10 || (n == limit / 10 && digit > limit % 10))
            overflow = 1;
        else
            n = 10 * n + digit;
    }
    if (overflow)
        return RUNE_RANGE;
    *out = n > INT64_MAX ? INT64_MIN : negative ? -(int64_t)n : (int64_t)n;
    return RUNE_OK;
}
