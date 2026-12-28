#pragma once
#include <stddef.h>
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
#include "packed.h"
#endif

// Inline fixed sizes and copy small dynamic buffers using overlapping
// first/last chunks within the buffer. As for memcpy, src and dst must
// not overlap. Leave large transfers to the platform implementation.
static inline void *rune_memcpy(void *dst, const void *src, size_t n) {
    if (!n)
        return dst;
    if (__builtin_constant_p(n) || n > 32)
        return __builtin_memcpy(dst, src, n);
    unsigned char *d = dst;
    const unsigned char *s = src;
    if (n >= 16) {
        __builtin_memcpy(d, s, 16);
        __builtin_memcpy(d + n - 16, s + n - 16, 16);
    } else if (n >= 8) {
        __builtin_memcpy(d, s, 8);
        __builtin_memcpy(d + n - 8, s + n - 8, 8);
    } else if (n >= 4) {
        __builtin_memcpy(d, s, 4);
        __builtin_memcpy(d + n - 4, s + n - 4, 4);
    } else {
        d[0] = s[0];
        d[n/2] = s[n/2];
        d[n-1] = s[n-1];
    }
    return dst;
}

// Copy bytes between ranges that may overlap.
static inline void *rune_memmove(void *dst, const void *src, size_t n) {
    return n ? __builtin_memmove(dst, src, n) : dst;
}

static inline void *rune_memset(void *dst, int value, size_t n) {
    void *result = dst;
    __asm__ volatile("rep stosb" : "+D"(dst), "+c"(n) : "a"((unsigned char)value) : "memory");
    return result;
}

static inline int rune_memcmp(const void *left, const void *right, size_t n) {
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
    if (n > 128 || (n && n < sizeof(rune_pack)))
        return __builtin_memcmp(left, right, n);
    const unsigned char *a = left, *b = right;
    while (n >= sizeof(rune_pack)) {
        rune_mask diff = RUNE_ALL ^ rune_equal(rune_load(a), rune_load(b));
        if (diff) {
            unsigned i = __builtin_ctzll(diff);
            return a[i] - b[i];
        }
        a += sizeof(rune_pack);
        b += sizeof(rune_pack);
        n -= sizeof(rune_pack);
    }
    for (size_t i = 0; i < n; i++)
        if (a[i] != b[i])
            return a[i] - b[i];
    return 0;
#else
    return n ? __builtin_memcmp(left, right, n) : 0;
#endif
}

static inline void *rune_memchr(const void *src, int value, size_t n) {
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
    if (n > 128 || (n && n < sizeof(rune_pack)))
        return __builtin_memchr(src, value, n);
    const unsigned char *p = src;
    while (n >= sizeof(rune_pack)) {
        rune_mask found = rune_equal(rune_load(p), rune_splat(value));
        if (found)
            return (void *)(p + __builtin_ctzll(found));
        p += sizeof(rune_pack);
        n -= sizeof(rune_pack);
    }
    for (size_t i = 0; i < n; i++)
        if (p[i] == (unsigned char)value)
            return (void *)(p + i);
    return NULL;
#else
    return n ? __builtin_memchr(src, value, n) : NULL;
#endif
}

// Return the number of equal bytes from the beginning of the two ranges.
static inline size_t rune_memprefix(const unsigned char *a, const unsigned char *b, size_t n) {
    size_t i = 0;
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
    // The platform's memcmp chooses a suitable CPU implementation. This
    // handles the common equal case without scanning twice.
    if (n > 128 && !__builtin_memcmp(a, b, n))
        return n;
    while (n - i >= sizeof(rune_pack)) {
        rune_mask diff = RUNE_ALL ^ rune_equal(rune_load(a + i), rune_load(b + i));
        if (diff)
            return i + __builtin_ctzll(diff);
        i += sizeof(rune_pack);
    }
#endif
    while (i < n && a[i] == b[i])
        i++;
    return i;
}

static inline size_t rune_memcount(const unsigned char *data, unsigned char byte, size_t n) {
    size_t total = 0, i = 0;
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
    rune_pack value = rune_splat(byte);
    while (n - i >= sizeof(rune_pack)) {
        total += __builtin_popcountll(rune_equal(rune_load(data + i), value));
        i += sizeof(rune_pack);
    }
#endif
    for (; i < n; i++)
        total += data[i] == byte;
    return total;
}

static inline size_t rune_strlen(const char *s) {
    const char *end = s;
    while (*end)
        end++;
    return (size_t)(end - s);
}

// Stop at the first zero byte or at the end of the supplied range.
static inline size_t rune_strnlen(const char *s, size_t limit) {
    size_t n = 0;
    while (n < limit && s[n])
        n++;
    return n;
}

static inline char *rune_strchr(const char *s, int value) {
    do {
        if ((unsigned char)*s == (unsigned char)value)
            return (char *)s;
    } while (*s++);
    return NULL;
}

static inline char *rune_strpbrk(const char *s, const char *set) {
    for (; *s; s++)
        if (rune_strchr(set, *s))
            return (char *)s;
    return NULL;
}
