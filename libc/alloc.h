#pragma once
#include "pages.h"
#include "memory.h"

// Private, single-threaded runtime allocator. A bin links only slabs with
// spare capacity. Full slabs are reached via the allocation's owner field.
enum { RUNE_SLAB_BYTES = 65536, RUNE_BIN_COUNT = 9 };
typedef struct rune_slab rune_slab;
typedef union rune_chunk rune_chunk;
union rune_chunk {
    struct {
        rune_slab *owner;
        size_t requested;
    } live;
    rune_chunk *next;
    _Alignas(16) unsigned char alignment;
};
struct rune_slab {
    rune_slab **bin, **prev, *next;
    rune_chunk *available;
    size_t used, bytes, stride, cursor;
};
#define RUNE_SLAB_START ((sizeof(rune_slab) + 15u) & ~(size_t)15)

static inline void rune_attach(rune_slab *s) {
    s->prev = s->bin;
    s->next = *s->bin;
    if (s->next) s->next->prev = &s->next;
    *s->bin = s;
}
static inline void rune_detach(rune_slab *s) {
    *s->prev = s->next;
    if (s->next) s->next->prev = s->prev;
    s->prev = NULL;
}

static inline void *rune_malloc(size_t size) {
    static rune_slab *bins[RUNE_BIN_COUNT];
    if (size > PTRDIFF_MAX - sizeof(rune_chunk) - RUNE_SLAB_START) return NULL;
    size_t total = size + sizeof(rune_chunk);
    rune_chunk *chunk;
    rune_slab *s;
    if (total > 8192) {
        size_t bytes = RUNE_SLAB_START + total;
        s = rune_map(bytes);
        if (!s) return NULL;
        *s = (rune_slab){.bytes = bytes, .stride = total};
        chunk = (rune_chunk *)((unsigned char *)s + RUNE_SLAB_START);
    } else {
        // ceil(log2(total)), with a minimum stride of 32 bytes.
        unsigned shift = 32u - __builtin_clz((unsigned)total - 1);
        if (shift < 5) shift = 5;
        rune_slab **bin = &bins[shift - 5];
        s = *bin;
        if (!s) {
            s = rune_map(RUNE_SLAB_BYTES);
            if (!s) return NULL;
            *s = (rune_slab){
                .bin = bin, .bytes = RUNE_SLAB_BYTES, .stride = 1u << shift, .cursor = RUNE_SLAB_START};
            rune_attach(s);
        }
        if (s->available) {
            chunk = s->available;
            s->available = chunk->next;
        } else {
            chunk = (rune_chunk *)((unsigned char *)s + s->cursor);
            s->cursor += s->stride;
        }
        if (!s->available && s->cursor + s->stride > s->bytes) rune_detach(s);
    }
    s->used++;
    chunk->live.owner = s;
    chunk->live.requested = size;
    return chunk + 1;
}

static inline void rune_free(void *ptr) {
    if (!ptr) return;
    rune_chunk *chunk = (rune_chunk *)ptr - 1;
    rune_slab *s = chunk->live.owner;
    // Keep at most one empty slab per class to amortize page calls.
    if (--s->used == 0 && (!s->bin || *s->bin != s || s->next)) {
        if (s->prev) rune_detach(s);
        rune_unmap(s, s->bytes);
        return;
    }
    chunk->next = s->available;
    s->available = chunk;
    if (!s->prev) rune_attach(s);
}

static inline void *rune_calloc(size_t count, size_t width) {
    size_t size;
    if (__builtin_mul_overflow(count, width, &size)) return NULL;
    void *ptr = rune_malloc(size);
    if (ptr) rune_memset(ptr, 0, size);
    return ptr;
}

static inline void *rune_realloc(void *ptr, size_t size) {
    if (!ptr) return rune_malloc(size);
    if (!size) {
        rune_free(ptr);
        return NULL;
    }
    rune_chunk *chunk = (rune_chunk *)ptr - 1;
    if (size <= chunk->live.owner->stride - sizeof(*chunk)) {
        chunk->live.requested = size;
        return ptr;
    }
    void *replacement = rune_malloc(size);
    if (!replacement) return NULL;
    rune_memcpy(replacement, ptr, chunk->live.requested);
    rune_free(ptr);
    return replacement;
}
