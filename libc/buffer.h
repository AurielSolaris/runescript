#pragma once
#include "alloc.h"
#include "format.h"

// Length-delimited output can contain NUL bytes. Always keep one extra
// terminator for callers that pass diagnostics through a C string API.
typedef struct {
    char *data;
    size_t length, capacity;
} rune_buffer;

static inline int rune_append(rune_buffer *b, const void *src, size_t size) {
    if (size > SIZE_MAX - b->length - 1) return 0;
    size_t need = b->length + size + 1;
    if (need > b->capacity) {
        size_t capacity = b->capacity ? b->capacity * 2 : 64;
        if (capacity < need) capacity = need;
        char *p = rune_realloc(b->data, capacity);
        if (!p) return 0;
        b->data = p;
        b->capacity = capacity;
    }
    if (size) __builtin_memcpy(b->data + b->length, src, size);
    b->length += size;
    b->data[b->length] = 0;
    return 1;
}

static inline int rune_append_text(rune_buffer *b, const char *s) {
    return rune_append(b, s, rune_strlen(s));
}
