#pragma once
#include "big.h"
#include "memory.h"

// Caller supplies RUNE_NUMBER_CAP bytes. Return the byte length without NUL.
enum { RUNE_NUMBER_CAP = 32 };
static inline size_t rune_format_u64(char *out, uint64_t x) {
    static const char pairs[] = "0001020304050607080910111213141516171819"
                                "2021222324252627282930313233343536373839"
                                "4041424344454647484950515253545556575859"
                                "6061626364656667686970717273747576777879"
                                "8081828384858687888990919293949596979899";
    char buf[20];
    char *end = buf + sizeof(buf), *p = end;
    while (x >= 100) {
        p -= 2;
        rune_memcpy(p, pairs + 2 * (x % 100), 2);
        x /= 100;
    }
    if (x < 10)
        *--p = '0' + x;
    else {
        p -= 2;
        rune_memcpy(p, pairs + 2 * x, 2);
    }
    size_t n = (size_t)(end - p);
    if (n > sizeof(buf)) __builtin_trap();
    __builtin_memcpy(out, p, n);
    out[n] = 0;
    return n;
}

static inline size_t rune_format_i64(char *out, int64_t x) {
    if (x >= 0) return rune_format_u64(out, (uint64_t)x);
    *out = '-';
    return 1 + rune_format_u64(out + 1, 0 - (uint64_t)x);
}

static inline size_t rune_format_text(char *out, const char *text) {
    size_t n = 0;
    while ((out[n] = text[n]) != 0) n++;
    return n;
}

// Render digits * 10^(point-count) using RuneScript's notation thresholds.
static inline size_t rune_layout(char *out, const char *digits, int count, int point) {
    if (count < 1 || count > 17) __builtin_trap();
    char *p = out;
    if (point > 0 && point <= 21) {
        for (int i = 0; i < point; i++) *p++ = i < count ? digits[i] : '0';
        if (count > point) {
            *p++ = '.';
            for (int i = point; i < count; i++) *p++ = digits[i];
        }
    } else if (point <= 0 && point > -6) {
        *p++ = '0';
        *p++ = '.';
        while (point++ < 0) *p++ = '0';
        __builtin_memcpy(p, digits, count);
        p += count;
    } else {
        *p++ = digits[0];
        if (count > 1) {
            *p++ = '.';
            __builtin_memcpy(p, digits + 1, count - 1);
            p += count - 1;
        }
        *p++ = 'e';
        if (point >= 1) *p++ = '+';
        p += rune_format_i64(p, point - 1);
    }
    *p = 0;
    return p - out;
}

#if defined(__SIZEOF_INT128__)
// At this scale the entire round-trip interval is strictly narrower than
// one decimal unit. If it contains an integer, that integer is unique.
// Removing trailing zeros then gives the shortest decimal at any coarser
// scale. An ambiguous or missed candidate goes through the exact path.
static inline size_t rune_short_decimal(char *out, uint64_t m, unsigned shift, int asymmetric) {
    static const uint64_t ten[] = {1,
                                   10,
                                   100,
                                   1000,
                                   10000,
                                   100000,
                                   1000000,
                                   10000000,
                                   100000000,
                                   1000000000,
                                   UINT64_C(10000000000),
                                   UINT64_C(100000000000),
                                   UINT64_C(1000000000000),
                                   UINT64_C(10000000000000),
                                   UINT64_C(100000000000000),
                                   UINT64_C(1000000000000000),
                                   UINT64_C(10000000000000000),
                                   UINT64_C(100000000000000000),
                                   UINT64_C(1000000000000000000)};
    unsigned places = shift * 1233u >> 12;
    uint64_t factor = ten[places];
    uint64_t unit = UINT64_C(1) << shift;
    if (factor >= unit) return 0;
    __uint128_t scaled = (__uint128_t)m * factor;
    uint64_t rem = (uint64_t)scaled & (unit - 1);
    int up = rem > unit / 2;
    uint64_t distance = up ? unit - rem : rem;
    unsigned multiplier = !up && asymmetric ? 4 : 2;
    if (distance * multiplier > factor || (distance * multiplier == factor && (m & 1))) {
        // No coarser scale can work. The next decimal grid is at least
        // one unit per ulp. Round its nearest point once, ties to even.
        if (asymmetric) return 0;
        scaled *= 10;
        places++;
        rem = (uint64_t)scaled & (unit - 1);
        up = rem > unit / 2 || (rem == unit / 2 && ((scaled >> shift) & 1));
        if (factor * 10 < unit) return 0;
    }
    uint64_t v = (uint64_t)(scaled >> shift) + up;
    while (v % 10000 == 0) {
        v /= 10000;
        places -= 4;
    }
    while (v % 10 == 0) {
        v /= 10;
        places--;
    }
    char digits[RUNE_NUMBER_CAP];
    int n = (int)rune_format_u64(digits, v);
    return rune_layout(out, digits, n, n - (int)places);
}
#endif

// Exact interval digit generation. The lower neighbor is closer at a
// normal power of two, except at the smallest normal exponent.
static inline size_t rune_format_float(char *out, double input, int bits) {
    uint64_t raw;
    int fraction, bias, max_exp;
    if (bits == 32) {
        float f = (float)input;
        uint32_t u;
        rune_memcpy(&u, &f, 4);
        raw = u;
        fraction = 23;
        bias = 127;
        max_exp = 255;
    } else {
        rune_memcpy(&raw, &input, 8);
        fraction = 52;
        bias = 1023;
        max_exp = 2047;
    }
    int negative = raw >> (bits == 32 ? 31 : 63);
    int exp = (raw >> fraction) & max_exp;
    uint64_t lead = UINT64_C(1) << fraction;
    uint64_t m = raw & (lead - 1);
    if (exp == max_exp) return rune_format_text(out, m ? "NaN" : negative ? "-Infinity" : "Infinity");
    if (!exp && !m) return rune_format_text(out, "0");
    if (negative) *out++ = '-';
    int asymmetric = exp > 1 && !m;
    if (exp) m |= lead;
    int e = (exp ? exp : 1) - bias - fraction;
    if (e <= 0 && e >= -fraction && !(m & ((UINT64_C(1) << -e) - 1)))
        return negative + rune_format_u64(out, m >> -e);

#if defined(__SIZEOF_INT128__)
    if (bits == 64 && e < 0 && e >= -62) {
        size_t length = rune_short_decimal(out, m, -e, asymmetric);
        if (length) return negative + length;
    }
#endif
    int even = !(m & 1);
    int shift = 2;
    uint64_t lo = asymmetric ? 1 : 2, hi = 2;
    if (bits == 32) {
        // Parsing rounds to binary64 first. A float32 midpoint is exact
        // and even in binary64, so include its half-ulp on the even side.
        shift = 54;
        lo <<= 52;
        hi <<= 52;
        unsigned top = 63 - __builtin_clzll(m);
        unsigned below = (m & (m - 1)) == 0;
        uint64_t lower = UINT64_C(1) << (top + 1 - below);
        uint64_t upper = UINT64_C(1) << (top + 1);
        lo = even ? lo + lower : lo - lower;
        hi = even ? hi + upper : hi - upper;
    }

    rune_big value, scale, minus, plus, gap;
    rune_big_set(&value, m);
    rune_big_shift(&value, shift);
    rune_big_set(&scale, 1);
    rune_big_set(&minus, lo);
    rune_big_set(&plus, hi);
    int power = e - shift;
    if (power < 0)
        rune_big_shift(&scale, -power);
    else {
        rune_big_shift(&value, power);
        rune_big_shift(&minus, power);
        rune_big_shift(&plus, power);
    }

    // Estimate the leading decimal position, then compare exact integers.
    int bin_exp = e + 63 - __builtin_clzll(m);
    int decade = (bin_exp * 30103 - (bin_exp < 0 ? 99999 : 0)) / 100000;
    if (decade >= 0)
        rune_big_pow10(&scale, decade);
    else {
        rune_big_pow10(&value, -decade);
        rune_big_pow10(&minus, -decade);
        rune_big_pow10(&plus, -decade);
    }
    if (rune_big_cmp(&value, &scale) < 0) {
        rune_big_mul_add(&value, 10, 0);
        rune_big_mul_add(&minus, 10, 0);
        rune_big_mul_add(&plus, 10, 0);
        decade--;
    }
    gap = scale;
    rune_big_mul_add(&gap, 10, 0);
    if (rune_big_cmp(&value, &gap) >= 0) {
        scale = gap;
        decade++;
    }

    char digits[18];
    int count = 0;
    for (;;) {
        unsigned digit = 0;
        while (rune_big_cmp(&value, &scale) >= 0) {
            rune_big_sub(&value, &scale);
            digit++;
        }
        gap = scale;
        rune_big_sub(&gap, &value);
        int down = rune_big_cmp(&value, &minus) < even;
        int up = rune_big_cmp(&gap, &plus) < even;
        if (count == 17) __builtin_trap();
        digits[count++] = '0' + digit;
        if (down || up) {
            int cmp = rune_big_cmp(&value, &gap);
            if (up && (!down || cmp > 0 || (!cmp && (digit & 1)))) {
                while (count && digits[count - 1] == '9') count--;
                if (count)
                    digits[count - 1]++;
                else {
                    digits[count++] = '1';
                    decade++;
                }
            }
            break;
        }
        rune_big_mul_add(&value, 10, 0);
        rune_big_mul_add(&minus, 10, 0);
        rune_big_mul_add(&plus, 10, 0);
    }
    while (count > 1 && digits[count - 1] == '0') count--;
    return negative + rune_layout(out, digits, count, decade + 1);
}
