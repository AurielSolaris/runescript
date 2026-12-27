#include <math.h>
#include "libc/matrix.h"
#ifdef RS_USE_MATRIX_CUDA
#include "libc/linux/matrix_cuda.h"
#endif

static Slot matrix_arg_fault(const Site *site, const char *message) {
    fail(site, message);
    rs_pending->kind = 3;
    return 0;
}

static Slot matrix_bits(double value) {
    Slot bits;
    rune_memcpy(&bits, &value, sizeof(bits));
    return bits;
}

static double *matrix_vector(Array *a) {
    return (double *)a->items;
}

static Array *matrix_row(Array *a, size_t i) {
    return (Array *)(uintptr_t)a->items[i];
}

static double *matrix_data(Array *a, size_t i) {
    return matrix_vector(matrix_row(a, i));
}

static bool matrix_values(const Array *v) {
    if (!v) return false;
    for (size_t i = 0; i < v->size; i++)
        if (v->items[i] == UINT64_C(0x7ff0000000000001)) return false;
    return true;
}

static bool matrix_input(const Array *m) {
    if (!m) return false;
    for (size_t i = 0; i < m->size; i++)
        if (!matrix_values((const Array *)(uintptr_t)m->items[i])) return false;
    return true;
}

static bool matrix_shape(Array *m, size_t *cols, const Site *site) {
    *cols = m->size ? matrix_row(m, 0)->size : 0;
    for (size_t i = 1; i < m->size; i++) {
        size_t n = matrix_row(m, i)->size;
        if (n != *cols) {
            char message[160];
            snprintf(message, sizeof(message),
                     "the matrix is not rectangular: row %zu has %zu column%s, row 0 has %zu",
                     i, n, n == 1 ? "" : "s", *cols);
            matrix_arg_fault(site, message);
            return false;
        }
    }
    return true;
}

static Array *matrix_new(size_t rows, size_t cols, const Site *site) {
    if (rows && (rows > PTRDIFF_MAX / sizeof(Slot) ||
                 cols > PTRDIFF_MAX / sizeof(double) / rows)) {
        fail(site, "the matrix is too large");
        rs_pending->kind = 1;
        return NULL;
    }
    Array *m = array_new(rows, SLOT_REF);
    for (size_t i = 0; i < rows; i++)
        m->items[i] = (uintptr_t)array_new(cols, SLOT_WORD);
    return m;
}

static Array *matrix_identity(size_t n, const Site *site) {
    Array *m = matrix_new(n, n, site);
    if (m)
        for (size_t i = 0; i < n; i++) matrix_data(m, i)[i] = 1;
    return m;
}

static Array *matrix_copy(Array *a, size_t n, const Site *site) {
    Array *m = matrix_new(n, n, site);
    if (m)
        for (size_t i = 0; i < n; i++)
            rune_memcpy(matrix_data(m, i), matrix_data(a, i), n * sizeof(double));
    return m;
}

static Array *matrix_product(Array *a, Array *b, size_t inner, size_t cols, const Site *site) {
    Array *out = matrix_new(a->size, cols, site);
    if (!out || !a->size || !cols) return out;
    // Borrow rows from managed arrays. The host dispatch has already
    // collected, and there is no collection inside this numeric operation.
    size_t count = a->size + inner;
    const double **inputs = rune_malloc(count * sizeof(*inputs));
    if (!inputs) no_memory();
    const double **left = inputs, **right = inputs + a->size;
    double **result = rune_malloc(a->size * sizeof(*result));
    if (!result) no_memory();
    for (size_t i = 0; i < a->size; i++) {
        left[i] = matrix_data(a, i);
        result[i] = matrix_data(out, i);
    }
    for (size_t k = 0; k < inner; k++) right[k] = matrix_data(b, k);
#ifdef RS_USE_MATRIX_CUDA
    if (!rune_matrix_cuda_mul(result, left, right, a->size, inner, cols))
#endif
        rune_matrix_mul(result, left, right, a->size, inner, cols);
    rune_free(result);
    rune_free(inputs);
    return out;
}

static Array *matrix_product32(Array *a, Array *b, size_t inner, size_t cols, const Site *site) {
    Array *out = matrix_new(a->size, cols, site);
    if (!out || !a->size || !cols) return out;
    float *row = rune_malloc(cols * sizeof(*row));
    if (!row) no_memory();
    for (size_t i = 0; i < a->size; i++) {
        const double *left = matrix_data(a, i);
        for (size_t j = 0; j < cols; j++) row[j] = 0;
        for (size_t k = 0; k < inner; k++)
            rune_matrix_accumulate32(row, (float)left[k], matrix_data(b, k), cols);
        double *result = matrix_data(out, i);
        for (size_t j = 0; j < cols; j++) result[j] = row[j];
    }
    rune_free(row);
    return out;
}

static size_t matrix_pivot(Array *a, size_t k) {
    size_t p = k;
    for (size_t i = k + 1; i < a->size; i++)
        if (fabs(matrix_data(a, i)[k]) > fabs(matrix_data(a, p)[k])) p = i;
    return p;
}

static void matrix_swap(Array *a, size_t i, size_t j) {
    Slot elem = a->items[i];
    a->items[i] = a->items[j];
    a->items[j] = elem;
}

static Slot matrix_eliminate(int op, Array *a, Array *b, const Site *site) {
    size_t n = a->size;
    Array *work = matrix_copy(a, n, site);
    if (!work) return 0;
    Array *inv = NULL, *rhs = NULL;
    if (op == MATRIX_INVERSE) {
        inv = matrix_identity(n, site);
        if (!inv) return 0;
    }
    if (op == MATRIX_SOLVE) {
        rhs = array_new(n, SLOT_WORD);
        if (n) rune_memcpy(rhs->items, b->items, n * sizeof(Slot));
    }

    double det = 1;
    int64_t exponent = 0;
    for (size_t k = 0; k < n; k++) {
        size_t p = matrix_pivot(work, k);
        double pivot = matrix_data(work, p)[k];
        if (!pivot)
            return op == MATRIX_DET ? 0 : fail(site, "the matrix is singular");
        matrix_swap(work, p, k);
        const double *top = matrix_data(work, k);

        if (inv) {
            matrix_swap(inv, p, k);
            double *row = matrix_data(work, k), *inverse_row = matrix_data(inv, k);
            for (size_t j = 0; j < n; j++) {
                row[j] = rune_matrix_round(row[j] / pivot);
                inverse_row[j] = rune_matrix_round(inverse_row[j] / pivot);
            }
            for (size_t i = 0; i < n; i++) {
                if (i == k) continue;
                double *current = matrix_data(work, i), *inverse = matrix_data(inv, i);
                double factor = current[k];
                for (size_t j = 0; j < n; j++) {
                    current[j] = rune_matrix_round(current[j] - rune_matrix_round(factor * top[j]));
                    inverse[j] = rune_matrix_round(inverse[j] - rune_matrix_round(factor * inverse_row[j]));
                }
            }
            continue;
        }
        if (rhs) {
            matrix_swap(rhs, p, k);
        } else {
            if (p != k) det = -det;
            int e = 0, adjustment = 0;
            double fraction = frexp(pivot, &e);
            det = frexp(rune_matrix_round(det * fraction), &adjustment);
            exponent += e + adjustment;
        }
        for (size_t i = k + 1; i < n; i++) {
            double *row = matrix_data(work, i);
            double factor = rune_matrix_round(row[k] / pivot);
            for (size_t j = k + 1; j < n; j++)
                row[j] = rune_matrix_round(row[j] - rune_matrix_round(factor * top[j]));
            if (rhs) {
                double *y = matrix_vector(rhs);
                y[i] = rune_matrix_round(y[i] - rune_matrix_round(factor * y[k]));
            }
        }
    }
    if (inv) return (uintptr_t)inv;
    if (rhs) {
        double *x = matrix_vector(rhs);
        for (size_t i = n; i-- > 0;) {
            const double *row = matrix_data(work, i);
            double sum = x[i];
            for (size_t j = i + 1; j < n; j++)
                sum = rune_matrix_round(sum - rune_matrix_round(row[j] * x[j]));
            x[i] = rune_matrix_round(sum / row[i]);
        }
        return (uintptr_t)rhs;
    }
    if (exponent < -1075) exponent = -1075;
    if (exponent > 1025) exponent = 1025;
    return matrix_bits(ldexp(det, (int)exponent));
}

static Slot matrix_format(Array *a, size_t cols) {
    rune_buffer out = {0};
    for (size_t i = 0; i < a->size; i++) {
        if (i) trace_text(&out, "\n");
        trace_text(&out, "[");
        for (size_t j = 0; j < cols; j++) {
            char number[RUNE_NUMBER_CAP];
            if (j) trace_text(&out, ", ");
            size_t len = rune_format_float(number, matrix_data(a, i)[j], 64);
            trace_bytes(&out, number, len);
        }
        trace_text(&out, "]");
    }
    Bytes *text = copy_bytes(out.data, out.length);
    rune_free(out.data);
    return (uintptr_t)text;
}

static Slot matrix_host(int op, Slot first, Slot second, const Site *site, const Site *null_site) {
    const char *null_message = "operation requires a non-null value";
    char message[192];
    bool binary32 = op >= MATRIX_ADD32 && op <= MATRIX_MUL_VEC32;
    if (binary32) op -= MATRIX_ADD32 - MATRIX_ADD;
    if (op == MATRIX_ZEROS || op == MATRIX_IDENTITY) {
        if (first == (Slot)INT64_MIN || (op == MATRIX_ZEROS && second == (Slot)INT64_MIN))
            return fail(null_site, null_message);
        int64_t rows = (int64_t)first, cols = op == MATRIX_ZEROS ? (int64_t)second : rows;
        if (rows < 0 || cols < 0) {
            const char *dimension = op == MATRIX_IDENTITY ? "the size" :
                                    rows < 0 ? "the number of rows" : "the number of columns";
            snprintf(message, sizeof(message), "%s cannot be negative (%lld)", dimension,
                     (long long)(rows < 0 ? rows : cols));
            return matrix_arg_fault(site, message);
        }
        return (uintptr_t)(op == MATRIX_ZEROS ? matrix_new(rows, cols, site) : matrix_identity(rows, site));
    }

    Array *a = (Array *)(uintptr_t)first, *b = (Array *)(uintptr_t)second;
    bool two_matrices = op == MATRIX_MUL || op == MATRIX_ADD || op == MATRIX_SUB;
    bool vector_arg = op == MATRIX_MUL_VEC || op == MATRIX_SOLVE;
    if (!matrix_input(a) || (two_matrices && !matrix_input(b)) ||
        (vector_arg && !matrix_values(b)) ||
        (op == MATRIX_SCALE && second == UINT64_C(0x7ff0000000000001)))
        return fail(null_site, null_message);

    size_t rows = a->size, cols, bc = 0;
    if (!matrix_shape(a, &cols, site) || (two_matrices && !matrix_shape(b, &bc, site)))
        return 0;
    switch (op) {
    case MATRIX_ROWS: return rows;
    case MATRIX_COLS: return cols;
    case MATRIX_FORMAT: return matrix_format(a, cols);
    case MATRIX_MUL:
        if (cols == b->size) {
            if (binary32) return (uintptr_t)matrix_product32(a, b, cols, bc, site);
            return (uintptr_t)matrix_product(a, b, cols, bc, site);
        }
        snprintf(message, sizeof(message),
                 "cannot multiply a %zux%zu matrix by a %zux%zu matrix: the first has %zu column%s, the second %zu row%s",
                 rows, cols, b->size, bc, cols, cols == 1 ? "" : "s", b->size, b->size == 1 ? "" : "s");
        return matrix_arg_fault(site, message);
    case MATRIX_MUL_VEC: {
        if (cols != b->size) {
            snprintf(message, sizeof(message), "cannot multiply a %zux%zu matrix by a vector of length %zu",
                     rows, cols, b->size);
            return matrix_arg_fault(site, message);
        }
        Array *out = array_new(rows, SLOT_WORD);
        for (size_t i = 0; i < rows; i++) {
            const double *row = matrix_data(a, i), *v = matrix_vector(b);
            double sum = 0;
            if (binary32) {
                float sum32 = 0;
                for (size_t k = 0; k < cols; k++)
                    sum32 = rune_matrix_round32(sum32 + rune_matrix_round32((float)row[k] * (float)v[k]));
                sum = sum32;
            } else {
                for (size_t k = 0; k < cols; k++)
                    sum = rune_matrix_round(sum + rune_matrix_round(row[k] * v[k]));
            }
            matrix_vector(out)[i] = sum;
        }
        return (uintptr_t)out;
    }
    case MATRIX_DET: case MATRIX_INVERSE: case MATRIX_SOLVE:
        if (rows != cols) {
            snprintf(message, sizeof(message), "the matrix must be square, not %zux%zu", rows, cols);
            return matrix_arg_fault(site, message);
        }
        if (op == MATRIX_SOLVE && rows != b->size) {
            snprintf(message, sizeof(message), "cannot solve a %zux%zu system with a right-hand side of length %zu",
                     rows, cols, b->size);
            return matrix_arg_fault(site, message);
        }
        return matrix_eliminate(op, a, b, site);
    }
    if (two_matrices && (rows != b->size || cols != bc)) {
        snprintf(message, sizeof(message), "cannot %s a %zux%zu matrix and a %zux%zu matrix",
                 op == MATRIX_ADD ? "add" : "subtract", rows, cols, b->size, bc);
        return matrix_arg_fault(site, message);
    }
    bool transpose = op == MATRIX_TRANSPOSE;
    Array *out = matrix_new(transpose ? cols : rows, transpose ? rows : cols, site);
    if (!out) return 0;
    for (size_t i = 0; i < rows; i++) {
        const double *row = matrix_data(a, i), *right = two_matrices ? matrix_data(b, i) : NULL;
        double *dest = transpose ? NULL : matrix_data(out, i);
        for (size_t j = 0; j < cols; j++) {
            if (transpose) {
                matrix_row(out, j)->items[i] = matrix_row(a, i)->items[j];
            } else if (op == MATRIX_SCALE) {
                double factor = rune_from_bits(second);
                dest[j] = binary32 ? (double)rune_matrix_round32((float)row[j] * (float)factor) : row[j] * factor;
            } else if (binary32) {
                float lhs = (float)row[j], rhs = (float)right[j];
                dest[j] = rune_matrix_round32(op == MATRIX_ADD ? lhs + rhs : lhs - rhs);
            } else {
                dest[j] = op == MATRIX_ADD ? row[j] + right[j] : row[j] - right[j];
            }
        }
    }
    return (uintptr_t)out;
}
