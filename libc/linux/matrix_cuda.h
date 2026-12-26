#pragma once
#include <dlfcn.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include "../alloc.h"
#include "matrix_ptx.h"

// Linux x86-64 CUDA Driver API subset. The native runtime is single-threaded.
// The context is current only within matrix calls.
typedef uint64_t rune_cuda_ptr;
static struct {
    void *driver, *context, *kernel;
    bool tried;
    int (*init)(unsigned);
    int (*device_get)(int *, int);
    int (*context_create)(void **, unsigned, int);
    int (*context_destroy)(void *);
    int (*context_push)(void *);
    int (*context_pop)(void **);
    int (*module_load)(void **, const void *);
    int (*module_function)(void **, void *, const char *);
    int (*alloc)(rune_cuda_ptr *, size_t);
    int (*free)(rune_cuda_ptr);
    int (*upload)(rune_cuda_ptr, const void *, size_t);
    int (*download)(void *, rune_cuda_ptr, size_t);
    int (*launch)(void *, unsigned, unsigned, unsigned, unsigned, unsigned,
                  unsigned, unsigned, void *, void **, void **);
} rune_cuda;

static void rune_matrix_cuda_close(void) {
    if (rune_cuda.context)
        rune_cuda.context_destroy(rune_cuda.context);
    if (rune_cuda.driver)
        dlclose(rune_cuda.driver);
    rune_cuda.context = rune_cuda.driver = NULL;
}

static bool rune_matrix_cuda_open(void) {
    if (rune_cuda.tried) return rune_cuda.context != NULL;
    rune_cuda.tried = true;

    rune_cuda.driver = dlopen("libcuda.so.1", RTLD_LOCAL | RTLD_NOW);
    if (!rune_cuda.driver) return false;
#define RUNE_CUDA_LOAD(field, name) \
    if (!(rune_cuda.field = (__typeof__(rune_cuda.field))dlsym(rune_cuda.driver, name))) goto failed
    RUNE_CUDA_LOAD(init, "cuInit");
    RUNE_CUDA_LOAD(device_get, "cuDeviceGet");
    RUNE_CUDA_LOAD(context_create, "cuCtxCreate_v2");
    RUNE_CUDA_LOAD(context_destroy, "cuCtxDestroy_v2");
    RUNE_CUDA_LOAD(context_push, "cuCtxPushCurrent_v2");
    RUNE_CUDA_LOAD(context_pop, "cuCtxPopCurrent_v2");
    RUNE_CUDA_LOAD(module_load, "cuModuleLoadData");
    RUNE_CUDA_LOAD(module_function, "cuModuleGetFunction");
    RUNE_CUDA_LOAD(alloc, "cuMemAlloc_v2");
    RUNE_CUDA_LOAD(free, "cuMemFree_v2");
    RUNE_CUDA_LOAD(upload, "cuMemcpyHtoD_v2");
    RUNE_CUDA_LOAD(download, "cuMemcpyDtoH_v2");
    RUNE_CUDA_LOAD(launch, "cuLaunchKernel");
#undef RUNE_CUDA_LOAD

    int device;
    void *module, *popped;
    if (rune_cuda.init(0) || rune_cuda.device_get(&device, 0) ||
        rune_cuda.context_create(&rune_cuda.context, 0, device) ||
        rune_cuda.module_load(&module, rune_matrix_ptx) ||
        rune_cuda.module_function(&rune_cuda.kernel, module, "rune_matrix_product") ||
        rune_cuda.context_pop(&popped) || atexit(rune_matrix_cuda_close))
        goto failed;
    return true;

failed:
    rune_matrix_cuda_close();
    return false;
}

static bool rune_matrix_cuda_mul(double *const *out, const double *const *a,
                                const double *const *b, size_t rows,
                                size_t inner, size_t cols) {
    // Amortize transfer and launch overhead. The upper bound also keeps
    // the PTX kernel's element indices and grid dimensions in range.
    if (rows < 64 || inner < 64 || cols < 64 ||
        rows > 16384 || inner > 16384 || cols > 16384 ||
        rows * inner * cols < (UINT64_C(1) << 26) || !rune_matrix_cuda_open())
        return false;

    size_t left_size = rows * inner, right_size = inner * cols, out_size = rows * cols;
    size_t stage_size = left_size > right_size ? left_size : right_size;
    if (out_size > stage_size) stage_size = out_size;
    double *stage = rune_malloc(stage_size * sizeof(*stage));
    if (!stage) return false;

    rune_cuda_ptr da = 0, db = 0, dc = 0;
    bool ok = false;
    if (rune_cuda.context_push(rune_cuda.context)) {
        rune_free(stage);
        return false;
    }
    if (rune_cuda.alloc(&da, left_size * sizeof(*stage)) ||
        rune_cuda.alloc(&db, right_size * sizeof(*stage)) ||
        rune_cuda.alloc(&dc, out_size * sizeof(*stage)))
        goto done;

    for (size_t i = 0; i < rows; i++)
        rune_memcpy(stage + i * inner, a[i], inner * sizeof(*stage));
    if (rune_cuda.upload(da, stage, left_size * sizeof(*stage))) goto done;
    for (size_t i = 0; i < inner; i++)
        rune_memcpy(stage + i * cols, b[i], cols * sizeof(*stage));
    if (rune_cuda.upload(db, stage, right_size * sizeof(*stage))) goto done;

    uint32_t m = (uint32_t)rows, k = (uint32_t)inner, n = (uint32_t)cols;
    void *params[] = { &da, &db, &dc, &m, &k, &n };
    ok = !rune_cuda.launch(rune_cuda.kernel, (n + 15) / 16, (m + 15) / 16, 1,
                           16, 16, 1, 0, NULL, params, NULL) &&
         !rune_cuda.download(stage, dc, out_size * sizeof(*stage));

done:
    if (dc) rune_cuda.free(dc);
    if (db) rune_cuda.free(db);
    if (da) rune_cuda.free(da);
    void *popped;
    if (rune_cuda.context_pop(&popped)) {
        rune_matrix_cuda_close();
        ok = false;
    }
    if (ok)
        for (size_t i = 0; i < rows; i++)
            rune_memcpy(out[i], stage + i * cols, cols * sizeof(*stage));
    rune_free(stage);
    return ok;
}
