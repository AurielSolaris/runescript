#pragma once
#include <stddef.h>
#include <float.h>
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
#include <emmintrin.h>
#endif

static inline double rune_matrix_round(double value) {
#if FLT_EVAL_METHOD != 0
    volatile double rounded = value;
    return rounded;
#else
    return value;
#endif
}

static inline float rune_matrix_round32(float value) {
#if FLT_EVAL_METHOD != 0
    volatile float rounded = value;
    return rounded;
#else
    return value;
#endif
}

// Accumulate one row contribution in binary32. The column loop is independent
// across lanes and eligible for vectorization under the compiler's SIMD profile.
static inline void rune_matrix_accumulate32(float *restrict row, float left,
                                            const double *right, size_t cols) {
    for (size_t j = 0; j < cols; j++)
        row[j] = rune_matrix_round32(row[j] + rune_matrix_round32(left * (float)right[j]));
}

// Inputs and output are disjoint. Accumulate in ascending k order, with
// binary64 rounding after each multiply and add (compile with contraction off).
static inline void rune_matrix_mul(double *const *out, const double *const *a,
                                   const double *const *b, size_t rows,
                                   size_t inner, size_t cols) {
    if (!cols) return;
    for (size_t base = 0; base < inner;) {
        size_t end = inner - base > 32 ? base + 32 : inner;
        for (size_t i = 0; i < rows; i++) {
            double *restrict row = out[i];
            for (size_t k = base; k < end; k++) {
                double x = a[i][k];
                const double *right = b[k];
                size_t j = 0;
#if defined(__SSE2__) && !defined(RUNE_SCALAR_BYTE_KERNELS)
                __m128d left = _mm_set1_pd(x);
                for (; j + 1 < cols; j += 2) {
                    __m128d product = _mm_mul_pd(left, _mm_loadu_pd(right + j));
                    _mm_storeu_pd(row + j, _mm_add_pd(_mm_loadu_pd(row + j), product));
                }
#endif
                for (; j < cols; j++)
                    row[j] = rune_matrix_round(row[j] + rune_matrix_round(x * right[j]));
            }
        }
        base = end;
    }
}
