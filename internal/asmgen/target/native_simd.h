// Floating arrays use double-width slots even for binary32. Convert only at
// the packed operation boundary so the array layout stays shared.
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
#include <emmintrin.h>

static inline __m128 simd_load32(const double *p) {
    return _mm_movelh_ps(_mm_cvtpd_ps(_mm_loadu_pd(p)), _mm_cvtpd_ps(_mm_loadu_pd(p + 2)));
}

static inline void simd_store32(double *p, __m128 v) {
    _mm_storeu_pd(p, _mm_cvtps_pd(v));
    _mm_storeu_pd(p + 2, _mm_cvtps_pd(_mm_movehl_ps(v, v)));
}

#define SIMD32(operator, packed) \
    for (size_t i = 0; i < n; i += 4) \
        simd_store32(out + i, packed(simd_load32(a + i), simd_load32(b + i)))
#define SIMD64(operator, packed) \
    for (size_t i = 0; i < n; i += 2) \
        _mm_storeu_pd(out + i, packed(_mm_loadu_pd(a + i), _mm_loadu_pd(b + i)))
#else
#define SIMD32(operator, packed) \
    for (size_t i = 0; i < n; i++) \
        out[i] = rune_matrix_round32((float)a[i] operator (float)b[i])
#define SIMD64(operator, packed) \
    for (size_t i = 0; i < n; i++) \
        out[i] = rune_matrix_round(a[i] operator b[i])
#endif

static double simd_exp_approx(double x) {
    if (!(x >= -80 && x <= 80)) return exp(x);
    const double ln2 = 0x1.62e42fefa39efp-1;
    int k = (int)floor(x / ln2 + 0.5);
    double r = x - rune_matrix_round(k * ln2);
    double term = 1, sum = 1;
    for (int n = 1; n <= 7; n++) {
        term *= r / n;
        sum += term;
    }
    return ldexp(sum, k);
}

static Slot simd_host(int op, Array *left, Array *right, const Site *site, const Site *null_site) {
    bool binary32 = op < SIMD_ADD64;
    if (!binary32) op -= SIMD_ADD64 - SIMD_ADD32;
    bool binary = op <= SIMD_DOT32;
    bool shuffle = op == SIMD_SHUFFLE32;
    if (!matrix_values(left) || (binary && !matrix_values(right)) || (shuffle && !right))
        return fail(null_site, "operation requires a non-null value");
    if (shuffle && right->layout != SLOT_BYTE) {
        for (size_t i = 0; i < right->size; i++)
            if (array_load(right, i) == (Slot)INT64_MIN)
                return fail(null_site, "operation requires a non-null value");
    }
    size_t lanes = binary32 ? 4 : 2;
    size_t n = left->size;
    char message[100];
    if (n != lanes && n != 2 * lanes) {
        snprintf(message, sizeof(message), "expected %zu or %zu lanes, found %zu", lanes, 2 * lanes, n);
        return matrix_arg_fault(site, message);
    }
    if (binary && right->size != lanes && right->size != 2 * lanes) {
        snprintf(message, sizeof(message), "expected %zu or %zu lanes, found %zu", lanes, 2 * lanes, right->size);
        return matrix_arg_fault(site, message);
    }
    if (binary && n != right->size) {
        snprintf(message, sizeof(message), "vector lengths differ (%zu and %zu)", n, right->size);
        return matrix_arg_fault(site, message);
    }

    const double *a = matrix_vector(left), *b = binary ? matrix_vector(right) : NULL;
    if (op == SIMD_EQ32 || op == SIMD_LT32) {
        Slot mask = 0;
        for (size_t i = 0; i < n; i++)
            if (op == SIMD_EQ32 ? a[i] == b[i] : a[i] < b[i]) mask |= (Slot)1 << i;
        return mask;
    }
    if (op == SIMD_DOT32 || op == SIMD_SUM32) {
        if (binary32) {
            float sum = 0;
            for (size_t i = 0; i < n; i++) {
                float value = b ? rune_matrix_round32((float)a[i] * (float)b[i]) : (float)a[i];
                sum = rune_matrix_round32(sum + value);
            }
            return matrix_bits(sum);
        }
        double sum = 0;
        for (size_t i = 0; i < n; i++)
            sum = rune_matrix_round(sum + (b ? rune_matrix_round(a[i] * b[i]) : a[i]));
        return matrix_bits(sum);
    }
    if (op == SIMD_MIN32 || op == SIMD_MAX32) {
        double best = a[0];
        for (size_t i = 1; i < n; i++) {
            double value = a[i];
            if (isnan(value)) return matrix_bits(value);
            if (op == SIMD_MIN32 ? value < best || (value == 0 && best == 0 && signbit(value)) :
                                   value > best || (value == 0 && best == 0 && !signbit(value)))
                best = value;
        }
        return matrix_bits(best);
    }
    if (shuffle && right->size != n) {
        snprintf(message, sizeof(message), "shuffle requires %zu indices, found %zu", n, right->size);
        return matrix_arg_fault(site, message);
    }
    Array *result = array_new(n, SLOT_WORD);
    double *out = matrix_vector(result);
    if (shuffle) {
        for (size_t i = 0; i < n; i++) {
            size_t index = array_load(right, i);
            if (index >= n) {
                snprintf(message, sizeof(message), "shuffle index %zu is outside %zu lanes", index, n);
                fail(site, message);
                rs_pending->kind = 1;
                return 0;
            }
            result->items[i] = left->items[index];
        }
    } else if (op == SIMD_EXP32 || op == SIMD_EXP_APPROX32) {
        for (size_t i = 0; i < n; i++) {
            double value = op == SIMD_EXP_APPROX32 ? simd_exp_approx(a[i]) : exp(a[i]);
            out[i] = binary32 ? (double)rune_matrix_round32((float)value) : value;
        }
    } else {
        switch (binary32 ? op : op + SIMD_ADD64 - SIMD_ADD32) {
        case SIMD_ADD32: SIMD32(+, _mm_add_ps); break;
        case SIMD_SUB32: SIMD32(-, _mm_sub_ps); break;
        case SIMD_MUL32: SIMD32(*, _mm_mul_ps); break;
        case SIMD_DIV32: SIMD32(/, _mm_div_ps); break;
        case SIMD_ADD64: SIMD64(+, _mm_add_pd); break;
        case SIMD_SUB64: SIMD64(-, _mm_sub_pd); break;
        case SIMD_MUL64: SIMD64(*, _mm_mul_pd); break;
        case SIMD_DIV64: SIMD64(/, _mm_div_pd); break;
        }
    }
    return (uintptr_t)result;
}

#undef SIMD32
#undef SIMD64
