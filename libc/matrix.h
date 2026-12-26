#pragma once
#include <stddef.h>
#include <float.h>

static inline double rune_matrix_round(double value) {
#if FLT_EVAL_METHOD != 0
    volatile double rounded = value;
    return rounded;
#else
    return value;
#endif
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
                for (size_t j = 0; j < cols; j++)
                    row[j] = rune_matrix_round(row[j] + rune_matrix_round(x * right[j]));
            }
        }
        base = end;
    }
}
