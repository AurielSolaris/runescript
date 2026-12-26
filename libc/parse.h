#pragma once
#include "big.h"
#include "decimal.h"
#include "memory.h"
#if defined(__SSE2__)
#include <emmintrin.h>
#endif

#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
// Consume eight ASCII digits only after the caller has checked the span.
// Saturating subtraction tests all eight lanes before any accumulation.
static inline int rune_digits8(const unsigned char *s, uint32_t *out) {
    __m128i raw = _mm_loadl_epi64((const __m128i *)s);
    __m128i d = _mm_sub_epi8(raw, _mm_set1_epi8('0'));
    __m128i bad = _mm_subs_epu8(d, _mm_set1_epi8(9));
    if (_mm_cvtsi128_si32(_mm_or_si128(bad, _mm_srli_si128(bad, 4)))) return 0;
    __m128i pairs = _mm_madd_epi16(_mm_unpacklo_epi8(d, _mm_setzero_si128()), _mm_set1_epi32(0x1000a));
    __m128i halves = _mm_madd_epi16(_mm_packs_epi32(pairs, pairs), _mm_set1_epi32(0x10064));
    *out = _mm_cvtsi128_si32(halves) * 10000u + _mm_cvtsi128_si32(_mm_srli_si128(halves, 4));
    return 1;
}
#endif

static inline double rune_from_bits(uint64_t bits) {
    double value;
    rune_memcpy(&value, &bits, sizeof(value));
    return value;
}

// Return the unsigned binary64 encoding of the nearest representable
// number. The quotient is normalized before extracting the significand.
static inline uint64_t rune_ratio_bits(rune_big *a, rune_big *b, int sticky) {
    int e = rune_big_bits(a) - rune_big_bits(b);
    if (e >= 0)
        rune_big_shift(b, e);
    else
        rune_big_shift(a, -e);
    if (rune_big_cmp(a, b) < 0) {
        rune_big_shift(a, 1);
        e--;
    }
    if (e > 1023) return UINT64_C(0x7ff0000000000000);
    if (e < -1075) return 0;
    unsigned count = e < -1022 ? e + 1075 : 53;
    uint64_t q = 0;
    for (unsigned i = 0; i < count; i++) {
        q <<= 1;
        if (rune_big_cmp(a, b) >= 0) {
            rune_big_sub(a, b);
            q++;
        }
        rune_big_shift(a, 1);
    }
    int half = rune_big_cmp(a, b);
    if (half > 0 || (half == 0 && (sticky || (q & 1)))) q++;
    // Addition carries into the next exponent when rounding over a power of two.
    return e < -1022 ? q : ((uint64_t)(e + 1022) << 52) + q;
}

#if defined(__SIZEOF_INT128__)
#include "powers.h"

// Round one endpoint of a binary interval. Leave extreme exponents to
// the full divider, including any rounding into or out of subnormal space.
static inline uint64_t rune_round_endpoint(__uint128_t value, int exponent) {
    uint64_t hi = value >> 64;
    int top = hi ? 127 - __builtin_clzll(hi) : 63 - __builtin_clzll((uint64_t)value);
    int e = exponent + top;
    if (e < -1022 || e > 1023) return 0;
    unsigned shift = top - 52;
    uint64_t q = value >> shift;
    __uint128_t half = (__uint128_t)1 << (shift - 1);
    __uint128_t rem = value & (2 * half - 1);
    if (rem > half || (rem == half && (q & 1))) q++;
    return ((uint64_t)(e + 1022) << 52) + q;
}

static inline uint64_t rune_decimal_interval(uint64_t m, int scale) {
    // The decimal point and retained digit count bound scale to [-342,308].
    unsigned row = (scale + 344) / 8, tail = (scale + 344) % 8;
    static const unsigned ten[] = {1, 10, 100, 1000, 10000, 100000, 1000000, 10000000};
    unsigned factor = ten[tail];
    unsigned shift = 31u - __builtin_clz(factor);
    // Keep the factor in [0.5,1] after shifting. Rounding the lower
    // endpoint down loses <1 unit, and the table error adds <=1 more.
    if (tail) shift++;
    __uint128_t base = (__uint128_t)rune_powers[row].m * factor >> shift;
    int e = rune_powers[row].e + (int)shift;
    __uint128_t lower = base * m;
    __uint128_t upper = lower + (__uint128_t)2 * m;
    uint64_t candidate = rune_round_endpoint(lower, e);
    return candidate && candidate == rune_round_endpoint(upper, e) ? candidate : 0;
}

// For a 19-digit significand and |scale| <= 27, powers of five fit in
// a single word. Separate the power of two to avoid a second rounding.
static inline uint64_t rune_small_ratio(uint64_t m, int scale) {
    static const uint64_t five[] = {1,
                                    5,
                                    25,
                                    125,
                                    625,
                                    3125,
                                    15625,
                                    78125,
                                    390625,
                                    1953125,
                                    9765625,
                                    48828125,
                                    244140625,
                                    1220703125,
                                    6103515625,
                                    30517578125,
                                    152587890625,
                                    762939453125,
                                    3814697265625,
                                    19073486328125,
                                    95367431640625,
                                    476837158203125,
                                    2384185791015625,
                                    11920928955078125,
                                    59604644775390625,
                                    298023223876953125,
                                    1490116119384765625,
                                    7450580596923828125};
    uint64_t q;
    int e;
    if (scale < 0) {
        uint64_t den = five[-scale];
        e = __builtin_clzll(den) - __builtin_clzll(m);
        if (e >= 0 ? m < (den << e) : (m << -e) < den) e--;
        // Normalize to exactly 53 quotient bits. The dividend needs
        // at most 116 bits and the divisor remains below 2^63.
        __uint128_t num = m;
        if (e <= 52)
            num <<= 52 - e;
        else
            den <<= e - 52;
        uint64_t rem;
        __asm__("divq %4"
                : "=a"(q), "=d"(rem)
                : "a"((uint64_t)num), "d"((uint64_t)(num >> 64)), "r"(den)
                : "cc");
        if (rem * 2 > den || (rem * 2 == den && (q & 1))) q++;
    } else {
        __uint128_t product = (__uint128_t)m * five[scale];
        uint64_t high = product >> 64;
        e = high ? 127 - __builtin_clzll(high) : 63 - __builtin_clzll((uint64_t)product);
        if (e <= 52)
            q = (uint64_t)product << (52 - e);
        else {
            int shift = e - 52;
            q = product >> shift;
            __uint128_t half = (__uint128_t)1 << (shift - 1);
            __uint128_t rem = product & (2 * half - 1);
            if (rem > half || (rem == half && (q & 1))) q++;
        }
    }
    return ((uint64_t)(e + scale + 1022) << 52) + q;
}
#endif

static const double rune_pow10[] = {1,    1e1,  1e2,  1e3,  1e4,  1e5,  1e6,  1e7,
                                    1e8,  1e9,  1e10, 1e11, 1e12, 1e13, 1e14, 1e15,
                                    1e16, 1e17, 1e18, 1e19, 1e20, 1e21, 1e22};

// RuneScript decimal grammar. Overflow yields infinity, underflow preserves
// the sign of zero. JSON callers separately enforce finite results.
static inline enum rune_parse_result rune_parse_general(const unsigned char *s, size_t n, double *out) {
    if (!n || n > PTRDIFF_MAX) return RUNE_SYNTAX;
    int neg = s[0] == '-';
    size_t i = neg || s[0] == '+';
    uint64_t sign = (uint64_t)neg << 63;
    if (n == 3 && !rune_memcmp(s, "NaN", 3)) {
        *out = rune_from_bits(UINT64_C(0x7ff8000000000001));
        return RUNE_OK;
    }
    if (n - i == 8 && !rune_memcmp(s + i, "Infinity", 8)) {
        *out = rune_from_bits(sign | UINT64_C(0x7ff0000000000000));
        return RUNE_OK;
    }
    // Every binary64 rounding midpoint has fewer than 800 significant
    // decimal digits. Beyond that, only whether the tail is nonzero matters.
    rune_big a;
    rune_big_set(&a, 0);
    uint64_t small = 0;
    unsigned kept = 0;
    int sticky = 0;
    size_t digits = 0, leading = 0, whole = 0;
    for (int part = 0; part < 2; part++) {
        size_t start = i;
        while (i < n && s[i] >= '0' && s[i] <= '9') {
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
            uint32_t chunk;
            if (n - i >= 8 && kept <= 10 && (kept || s[i] != '0') && rune_digits8(s + i, &chunk)) {
                small = small * 100000000 + chunk;
                i += 8;
                kept += 8;
                digits += 8;
                continue;
            }
#endif
            unsigned digit = s[i++] - '0';
            digits++;
            if (!kept && !digit) {
                leading++;
                continue;
            }
            if (kept < 19)
                small = 10 * small + digit;
            else if (kept < 800) {
                if (kept == 19) rune_big_set(&a, small);
                rune_big_mul_add(&a, 10, digit);
            } else {
                sticky |= digit;
                continue;
            }
            kept++;
        }
        if (start == i) return RUNE_SYNTAX;
        if (part) break;
        whole = digits;
        if (i == n || s[i] != '.') break;
        i++;
    }
    int64_t exp = 0;
    if (i < n && (s[i] == 'e' || s[i] == 'E')) {
        i++;
        int minus = i < n && s[i] == '-';
        if (i < n && (minus || s[i] == '+')) i++;
        if (i == n) return RUNE_SYNTAX;
        for (; i < n; i++) {
            unsigned d = s[i] - '0';
            if (d > 9) return RUNE_SYNTAX;
            if (exp <= (INT64_MAX - 9) / 10)
                exp = 10 * exp + d;
            else
                exp = INT64_MAX;
        }
        if (minus) exp = -exp;
    }
    if (i != n) return RUNE_SYNTAX;
    int64_t point;
    if (__builtin_add_overflow((int64_t)whole - (int64_t)leading, exp, &point))
        point = exp < 0 ? INT64_MIN : INT64_MAX;
    if (!kept || point < -323) {
        *out = rune_from_bits(sign);
        return RUNE_OK;
    }
    if (point > 309) {
        *out = rune_from_bits(sign | UINT64_C(0x7ff0000000000000));
        return RUNE_OK;
    }
    int scale = (int)point - (int)kept;
    if (kept <= 19) {
#if defined(__SSE2__)
        // Both operands must be exactly representable for a single IEEE rounding.
        if (small <= (UINT64_C(1) << 53) && scale >= -22 && scale <= 22 &&
            (_mm_getcsr() & _MM_ROUND_MASK) == _MM_ROUND_NEAREST) {
            double x = (double)small;
            x = scale < 0 ? x / rune_pow10[-scale] : x * rune_pow10[scale];
            *out = neg ? -x : x;
            return RUNE_OK;
        }
#endif
#if defined(__SIZEOF_INT128__)
        if (scale >= -27 && scale <= 27) {
            *out = rune_from_bits(sign | rune_small_ratio(small, scale));
            return RUNE_OK;
        }
        uint64_t candidate = rune_decimal_interval(small, scale);
        if (candidate) {
            *out = rune_from_bits(sign | candidate);
            return RUNE_OK;
        }
#endif
        rune_big_set(&a, small);
    }
    rune_big b;
    rune_big_set(&b, 1);
    if (scale < 0)
        rune_big_pow10(&b, -scale);
    else
        rune_big_pow10(&a, scale);
    *out = rune_from_bits(sign | rune_ratio_bits(&a, &b, sticky));
    return RUNE_OK;
}

// Up to 15 decimal digits fit exactly in binary64. Keep short, non-exponent
// inputs off the large-integer stack frame. The full parser handles any miss.
static inline enum rune_parse_result rune_parse_f64(const unsigned char *s, size_t n, double *out) {
    if (n && n <= 19) {
        int neg = s[0] == '-';
        size_t i = neg || s[0] == '+';
        size_t start = i;
        uint64_t value = 0;
        while (i < n && (unsigned)(s[i] - '0') < 10) value = value * 10 + s[i++] - '0';
        if (i > start) {
            if (i == n && i - start <= 15) {
                *out = neg ? -(double)value : (double)value;
                return RUNE_OK;
            }
#if defined(__SSE2__) || defined(__SIZEOF_INT128__)
            if (i + 1 < n && s[i] == '.') {
                size_t frac = ++i;
                while (i < n && (unsigned)(s[i] - '0') < 10) value = value * 10 + s[i++] - '0';
                if (i == n) {
#if defined(__SSE2__)
                    if (value <= (UINT64_C(1) << 53) &&
                        (_mm_getcsr() & _MM_ROUND_MASK) == _MM_ROUND_NEAREST) {
                        double x = (double)value / rune_pow10[i - frac];
                        *out = neg ? -x : x;
                        return RUNE_OK;
                    }
#endif
#if defined(__SIZEOF_INT128__)
                    if (value) {
                        *out = rune_from_bits(((uint64_t)neg << 63) |
                                              rune_small_ratio(value, -(int)(i - frac)));
                        return RUNE_OK;
                    }
#endif
                }
            }
#endif
        }
    }
    return rune_parse_general(s, n, out);
}
