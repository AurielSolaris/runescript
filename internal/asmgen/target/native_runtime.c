// Runtime support for the NASM backend's Linux x86 and x86-64 targets.
#define _GNU_SOURCE
#ifdef __i386__
#define _FILE_OFFSET_BITS 64
#define _TIME_BITS 64
#endif
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <setjmp.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>
#include <time.h>

#if defined(RS_REQUIRE_GLIBC) && !defined(__GLIBC__)
#error "the selected compiler does not provide glibc headers"
#elif defined(RS_REQUIRE_MUSL) && defined(__GLIBC__)
#error "the selected compiler provides glibc headers; use a musl-targeting compiler"
#endif

#include "libc/rune.h"

// Values always occupy eight bytes. Object headers and GC roots use native
// pointers, including on ILP32 where a value spans two pointer words.
typedef uint64_t Slot;
#define ROOT_WORDS (sizeof(Slot) / sizeof(uintptr_t))
typedef struct { size_t size; unsigned char data[]; } Bytes;
// Keep in sync with arrayLayout in host.go. Only REF slots are GC roots.
enum { SLOT_WORD, SLOT_REF, SLOT_I32, SLOT_U32, SLOT_ADAPTIVE, SLOT_ADAPTIVE_U, SLOT_BYTE };
typedef struct { size_t size; Slot *items; size_t capacity; uint8_t layout; } Array;
// Direct array and string operations in host.go use these offsets.
_Static_assert(offsetof(Array, size) == 0 && offsetof(Array, items) == sizeof(void *) &&
               offsetof(Array, layout) == 3 * sizeof(void *), "unexpected array layout");
_Static_assert(offsetof(Bytes, size) == 0 && offsetof(Bytes, data) == sizeof(void *),
               "unexpected string layout");
typedef struct { Bytes *path; rune_file fd; } Reader;
typedef struct { Bytes *message; Bytes *diagnostic; size_t kind; Slot id; } Error;
typedef struct { size_t message_offset; size_t trailer_size; size_t kind; size_t id; char format[]; } Site;

enum { CONCAT, COMPARE, ARGS, PREFIX, IO_ERROR, OPEN, READ_INPUT,
       READ_FILE, WRITE, CLOSE, INDEX, PARSE_SIGNED, ARRAY_NEW, ARRAY_PUSH, ARRAY_SET,
       STRING_LEN, RUNE_COUNT, STRING_INDEX, STRING_LAST_INDEX, STRING_COUNT, STRING_SUFFIX,
       STRING_FIELDS, STRING_JOIN, STRING_REPLACE, STRING_SLICE, FORMAT_VALUE, JSON_PARSE, JSON_STRINGIFY, JSON_LENGTH, JSON_ITEMS,
       JSON_GET, JSON_INT, JSON_FLOAT, JSON_BOOL, TIME_NOW, TIME_NANO, TIME_MILLI, TIME_SLEEP, TIME_LAST, PARSE_FLOAT,
       SET_NEW, SET_APPEND, SET_CONTAINS,
       GFX_RGBA, GFX_VECTOR, GFX_OPEN, GFX_CLOSE, GFX_SHOULD_CLOSE, GFX_SET_FPS,
       GFX_DELTA_TIME, GFX_BEGIN, GFX_END, GFX_CLEAR, GFX_RECTANGLE, GFX_CIRCLE,
       GFX_LINE, GFX_TEXT, GFX_KEY_DOWN, GFX_MOUSE_POSITION, GFX_MOUSE_PRESSED, GFX_MOUSE_DOWN,
       THROW, ARRAY_POP, ARRAY_INSERT, ARRAY_REMOVE, ARRAY_SLICE, ARRAY_REVERSE, ARRAY_SEARCH, ARRAY_REPLACE,
       STATIC_PREPARE, STATIC_READ, STATIC_WRITE, STATIC_RESET, SLOT_EQUAL, OBJECT_NEW, NEW_ERROR, ERROR_FIELD, FORMAT_STRUCT,
       STRING_CUT, STRING_BUILDER, STRING_WRITE, STRING_BUILT, STRING_BUILT_LEN,
       STRING_BUILDER_RESET, STRING_REPLACER, STRING_REPLACE_WITH, STRING_BYTES,
       CRYPTO_RANDOM_BYTES, CRYPTO_RANDOM_TEXT, CRYPTO_SHA256, CRYPTO_SHA512,
       CRYPTO_HMAC, CRYPTO_VERIFY_HMAC, CRYPTO_SEAL, CRYPTO_OPEN,
       STREAM_COMMON_PREFIX, STREAM_COUNT_BYTE,
       MATRIX_ZEROS, MATRIX_IDENTITY, MATRIX_ROWS, MATRIX_COLS, MATRIX_ADD, MATRIX_SUB,
       MATRIX_SCALE, MATRIX_MUL, MATRIX_MUL_VEC, MATRIX_TRANSPOSE, MATRIX_DET,
       MATRIX_INVERSE, MATRIX_SOLVE, MATRIX_FORMAT,
       MATRIX_ADD32, MATRIX_SUB32, MATRIX_SCALE32, MATRIX_MUL32, MATRIX_MUL_VEC32,
       SIMD_ADD32, SIMD_SUB32, SIMD_MUL32, SIMD_DIV32,
       SIMD_EQ32, SIMD_LT32, SIMD_DOT32, SIMD_SUM32, SIMD_MIN32, SIMD_MAX32,
       SIMD_SHUFFLE32, SIMD_EXP32, SIMD_EXP_APPROX32,
       SIMD_ADD64, SIMD_SUB64, SIMD_MUL64, SIMD_DIV64,
       SIMD_EQ64, SIMD_LT64, SIMD_DOT64, SIMD_SUM64, SIMD_MIN64, SIMD_MAX64,
       SIMD_SHUFFLE64, SIMD_EXP64, SIMD_EXP_APPROX64, UI_DESKTOP_SHOW, UI_DESKTOP_FRAME, UI_DESKTOP_CLOSE,
       ASYNC_SPAWN, ASYNC_AFTER, ASYNC_AWAIT };

// Managed pointers point to allocation starts. The compiler spills live
// managed values to its private stack before calling an allocating runtime
// helper.
typedef struct Block {
    struct Block *next;
    size_t size;
    size_t pointers;
    size_t pointer_offset;
    bool marked;
    bool reader;
    Bytes *object_label;
    uintptr_t data[];
} Block;

static Block *blocks;
static size_t live_bytes;
static size_t collect_at = 2 << 20;
static uintptr_t *stack_top;
static int process_argc;
static char **process_argv;
Error *rs_pending;

#ifdef RS_USE_ASYNC
typedef struct AsyncTask {
    rune_async_event event;
    uintptr_t callback;
    Error *failure;
    const Site *depth_site;
    struct AsyncTask *link;
    bool running, done, observed;
} AsyncTask;

static rune_async_queue async_queue;
static AsyncTask *async_active, *async_failed, *async_last_failure;
#endif

typedef struct { Slot value; unsigned state; } StaticField;
static void write_bytes(rune_file fd, const void *data, size_t length) {
    const unsigned char *p = data;
    while (length) {
        ssize_t n = rune_write(fd, p, length);
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) return;
        p += n;
        length -= n;
    }
}

static void no_memory(void) {
    static const char message[] = "runescript: native runtime out of memory\n";
    write_bytes(RUNE_STDERR, message, sizeof(message) - 1);
    exit(1);
}

static void *allocate(size_t size, size_t pointers, size_t offset) {
    if (size > SIZE_MAX - sizeof(Block) || live_bytes > SIZE_MAX - size)
        no_memory();
    Block *block = rune_malloc(sizeof(Block) + size);
    if (!block)
        no_memory();
    *block = (Block){.next = blocks, .size = size, .pointers = pointers,
                    .pointer_offset = offset};
    blocks = block;
    live_bytes += size;
    return block->data;
}

static int compare_address(const void *left, const void *right) {
    uintptr_t a = (uintptr_t)(*(Block *const *)left)->data;
    uintptr_t b = (uintptr_t)(*(Block *const *)right)->data;
    return (a > b) - (a < b);
}

static void mark(uintptr_t address, Block **index, size_t count) {
    size_t lo = 0, hi = count;
    while (lo < hi) {
        size_t mid = lo + (hi - lo) / 2;
        Block *block = index[mid];
        uintptr_t data = (uintptr_t)block->data;
        if (address == data) {
            if (block->marked)
                return;
            block->marked = true;
            for (size_t i = 0; i < block->pointers; i++)
                mark(block->data[block->pointer_offset + i], index, count);
            return;
        }
        if (address < data)
            hi = mid;
        else
            lo = mid + 1;
    }
}

static StaticField *static_fields;
static size_t static_count;

static StaticField *static_field(size_t index) {
    if (index >= static_count) {
        size_t count = index + 1;
        if (count > SIZE_MAX / sizeof(*static_fields)) no_memory();
        StaticField *fields = rune_realloc(static_fields, count * sizeof(*fields));
        if (!fields) no_memory();
        rune_memset(fields + static_count, 0, (count - static_count) * sizeof(*fields));
        static_fields = fields;
        static_count = count;
    }
    return static_fields + index;
}

static void collect(uintptr_t *stack) {
    if (live_bytes < collect_at)
        return;
    size_t count = 0;
    for (Block *b = blocks; b; b = b->next)
        count++;
    Block **index = rune_malloc(count * sizeof(*index));
    if (!index)
        no_memory();
    size_t i = 0;
    for (Block *b = blocks; b; b = b->next)
        index[i++] = b;
    qsort(index, count, sizeof(*index), compare_address);
    for (uintptr_t *word = stack; word < stack_top; word++)
        mark(*word, index, count);
    for (size_t field = 0; field < static_count; field++)
        if (static_fields[field].state == 2)
            mark((uintptr_t)static_fields[field].value, index, count);
#ifdef RS_USE_ASYNC
    for (rune_async_event *event = async_queue.first; event; event = event->next)
        mark((uintptr_t)event, index, count);
    for (AsyncTask *task = async_active; task; task = task->link)
        mark((uintptr_t)task, index, count);
    for (AsyncTask *task = async_failed; task; task = task->link)
        mark((uintptr_t)task, index, count);
#endif
    // The standard I/O environment owns open readers until explicit close
    // or process exit, even if the program has dropped its last reference.
    for (Block *block = blocks; block; block = block->next)
        if (block->reader && ((Reader *)block->data)->fd != RUNE_INVALID)
            mark((uintptr_t)block->data, index, count);
    rune_free(index);

    Block **link = &blocks;
    while (*link) {
        Block *block = *link;
        if (block->marked) {
            block->marked = false;
            link = &block->next;
        } else {
            live_bytes -= block->size;
            *link = block->next;
            rune_free(block);
        }
    }
    collect_at = live_bytes > (SIZE_MAX - (2 << 20)) / 2
        ? SIZE_MAX : 2 * live_bytes + (2 << 20);
}

static int64_t clock_offset;

static int64_t clock_nanos(clockid_t id) {
    struct timespec ts;
    clock_gettime(id, &ts);
    return ts.tv_sec * INT64_C(1000000000) + ts.tv_nsec;
}

void rs_init(int argc, char **argv, uintptr_t *top) {
    clock_offset = clock_nanos(CLOCK_REALTIME) - clock_nanos(CLOCK_MONOTONIC);
    process_argc = argc > 0 ? argc - 1 : 0;
    process_argv = argv + 1;
    stack_top = top;
    signal(SIGPIPE, SIG_IGN);
}

static Bytes *bytes(size_t length) {
    if (length > SIZE_MAX - sizeof(Bytes) - 1)
        no_memory();
    Bytes *value = allocate(sizeof(Bytes) + length + 1, 0, 0);
    value->size = length;
    value->data[length] = 0;
    return value;
}

static Bytes *copy_bytes(const void *source, size_t length) {
    Bytes *value = bytes(length);
    rune_memcpy(value->data, source, length);
    return value;
}

static Error *error_from_report(const Site *site, const char *report, size_t length) {
    const char *message = report + site->message_offset;
    Error *error = allocate(sizeof(*error), 2, 0);
    error->message = copy_bytes(message, length - site->message_offset - site->trailer_size);
    error->diagnostic = copy_bytes(report, length);
    error->kind = site->kind;
    error->id = site->id;
    return error;
}

// Site formats come only from the compiler. Keep the string argument a
// byte span so an embedded NUL cannot truncate a conversion diagnostic.
static Error *render_fault(const Site *site, int64_t a, int64_t b,
                           const char *before, const void *data, size_t length, const char *after) {
    rune_buffer out = {0};
    const char *p = site->format;
    unsigned integers = 0;
    while (*p) {
        const char *start = p;
        while (*p && *p != '%') p++;
        if (!rune_append(&out, start, (size_t)(p-start))) no_memory();
        if (!*p) break;
        p++;
        if (*p == '%') {
            if (!rune_append(&out, p++, 1)) no_memory();
        } else if (*p == 's') {
            p++;
            if (!rune_append_text(&out, before) ||
                !rune_append(&out, data, length == SIZE_MAX ? rune_strlen(data) : length) ||
                !rune_append_text(&out, after)) no_memory();
        } else {
            if (*p != 'l') abort();
            p++;
            if (*p == 'l') p++;
            if (*p++ != 'd' || integers >= 2) abort();
            char text[RUNE_NUMBER_CAP];
            size_t n = rune_format_i64(text, integers++ ? b : a);
            if (!rune_append(&out, text, n)) no_memory();
        }
    }
    Error *error = error_from_report(site, out.data, out.length);
    rune_free(out.data);
    return error;
}

Error *rs_make_fault(const Site *site, uintptr_t *stack, long a, long b, const char *c) {
    collect(stack);
    return render_fault(site, a, b, "", c, SIZE_MAX, "");
}

_Noreturn void rs_uncaught(Error *error) {
    write_bytes(RUNE_STDERR, error->diagnostic->data, error->diagnostic->size);
    exit(1);
}

static const char *error_name(size_t kind) {
    static const char *const names[] = {"Error", "RangeError", "TypeError", "ArgumentError"};
    return names[kind];
}

static uintptr_t fail(const Site *site, const char *message) {
    rs_pending = render_fault(site, 0, 0, "", message, SIZE_MAX, "");
    return 0;
}

#ifdef RS_USE_ASYNC
// The assembly bridge calls a tagged RuneScript function value and returns
// its uncaught error, restoring the native C frame in either case.
extern Error *rs_async_invoke(uintptr_t callback, unsigned depth);

static Slot async_schedule(uintptr_t callback, int64_t delay, const Site *site) {
    AsyncTask *task = allocate(sizeof(*task), 2, offsetof(AsyncTask, callback) / sizeof(uintptr_t));
    *task = (AsyncTask){.callback = callback, .depth_site = site};
    int64_t deadline = clock_nanos(CLOCK_MONOTONIC) + delay * INT64_C(1000000);
    rune_async_enqueue(&async_queue, &task->event, deadline);
    return (uintptr_t)task;
}

static void async_next(unsigned depth) {
    int64_t now = clock_nanos(CLOCK_MONOTONIC);
    rune_async_event *event = rune_async_take_ready(&async_queue, now);
    while (!event) {
        int64_t ns = async_queue.first->deadline - now;
        int64_t ms = ns / 1000000 + (ns % 1000000 != 0);
        if (rune_sleep_ms(ms) < 0) {
            static const char message[] = "runescript: native async timer failed\n";
            write_bytes(RUNE_STDERR, message, sizeof(message) - 1);
            exit(1);
        }
        now = clock_nanos(CLOCK_MONOTONIC);
        event = rune_async_take_ready(&async_queue, now);
    }
    AsyncTask *task = (AsyncTask *)event;
    if (depth >= 10000)
        rs_uncaught(render_fault(task->depth_site, 0, 0, "", "", 0, ""));
    task->link = async_active;
    async_active = task;
    task->running = true;
    task->failure = rs_async_invoke(task->callback, depth);
    task->callback = 0;
    task->running = false;
    task->done = true;
    async_active = task->link;
    task->link = NULL;
    if (task->failure) {
        if (async_last_failure)
            async_last_failure->link = task;
        else
            async_failed = task;
        async_last_failure = task;
    }
}

int rs_async_finish(int status) {
    while (async_queue.first)
        async_next(0);
    for (AsyncTask *task = async_failed; task; task = task->link)
        if (!task->observed)
            rs_uncaught(task->failure);
    return status;
}
#endif

static uintptr_t fail_bytes(const Site *site, const char *before, Bytes *value, const char *after) {
    rs_pending = render_fault(site, 0, 0, before, value->data, value->size, after);
    return 0;
}

static uintptr_t file_error(const Site *site, const char *op, Bytes *path, int err) {
    const char *reason = strerror(err);
    char first = reason[0];
    if (first >= 'A' && first <= 'Z')
        first += 'a' - 'A';
    rune_buffer message = {0};
    if (!rune_append_text(&message, "cannot ") || !rune_append_text(&message, op) ||
        !rune_append_text(&message, " ") || !rune_append(&message, path->data, path->size) ||
        !rune_append_text(&message, ": ") || !rune_append(&message, &first, 1) ||
        !rune_append_text(&message, reason+1)) no_memory();
    uintptr_t result = fail(site, message.data);
    rune_free(message.data);
    return result;
}

static Array *array_new(size_t length, uint8_t layout);

static uintptr_t read_chunk(const Site *site, Reader *reader, int64_t limit) {
    if (reader && reader->fd == RUNE_INVALID)
        return fail_bytes(site, "cannot read ", reader->path, ": reader is closed");
    if (limit <= 0)
        return fail(site, "byte count must be positive");
    // Stream reads are allowed to return any available nonempty chunk
    // up to limit. Match the reference reader's maximum buffer size.
    size_t cap = reader ? 65536 : 4096;
    if ((Slot)limit < cap)
        cap = (size_t)limit;
    Array *value = array_new(cap, SLOT_BYTE);
    ssize_t size;
    do {
        size = rune_read(reader ? reader->fd : RUNE_STDIN, value->items, cap);
    } while (size < 0 && errno == EINTR);
    if (size < 0)
        return reader ? file_error(site, "read", reader->path, errno)
                      : fail(site, "cannot read standard input");
    value->size = (size_t)size;
    return (uintptr_t)value;
}

static int compare(Bytes *a, Bytes *b) {
    if (!a || !b)
        return (a != NULL) - (b != NULL);
    size_t length = a->size < b->size ? a->size : b->size;
    int order = rune_memcmp(a->data, b->data, length);
    if (order != 0)
        return order;
    return (a->size > b->size) - (a->size < b->size);
}

static Slot parse_signed(const Site *site, Bytes *value, unsigned bits, Bytes *name) {
    int64_t n;
    enum rune_parse_result status = rune_parse_i64(value->data, value->size, &n);
    if (status == RUNE_OK && (bits == 64 ||
        (n >= -(INT64_C(1) << (bits - 1)) && n < (INT64_C(1) << (bits - 1)))))
        return (Slot)n;
    const char *reason = status == RUNE_SYNTAX ? "not an integer" : "out of range";
    char suffix[64];
    snprintf(suffix, sizeof(suffix), "\" to '%s': %s", name->data, reason);
    uintptr_t result = fail_bytes(site, "cannot convert \"", value, suffix);
    if (status == RUNE_SYNTAX)
        rs_pending->kind = 2;
    return result;
}

static void array_reserve(Array *array, size_t capacity) {
    size_t width = array->layout == SLOT_BYTE ? 1 :
        array->layout >= SLOT_I32 ? sizeof(uint32_t) : sizeof(Slot);
    if (capacity < array->size || capacity > SIZE_MAX / width)
        no_memory();
    void *items = allocate(capacity * width, array->layout == SLOT_REF ? capacity * ROOT_WORDS : 0, 0);
    if (array->size)
        rune_memcpy(items, array->items, array->size * width);
    rune_memset((unsigned char *)items + array->size * width, 0, (capacity - array->size) * width);
    array->items = items;
    array->capacity = capacity;
}

static Array *array_new(size_t length, uint8_t layout) {
    Array *array = allocate(sizeof(*array), 1, 1);
    *array = (Array){.layout = layout};
    if (length)
        array_reserve(array, length);
    array->size = length;
    return array;
}

static Slot array_load(Array *array, size_t index) {
    if (array->layout == SLOT_BYTE)
        return ((uint8_t *)array->items)[index];
    if (array->layout == SLOT_U32 || array->layout == SLOT_ADAPTIVE_U)
        return ((uint32_t *)array->items)[index];
    if (array->layout == SLOT_I32 || array->layout == SLOT_ADAPTIVE)
        return (Slot)(int64_t)((int32_t *)array->items)[index];
    return array->items[index];
}

static void array_store(Array *array, size_t index, Slot value) {
    if ((array->layout == SLOT_ADAPTIVE && (Slot)(int64_t)(int32_t)value != value) ||
        (array->layout == SLOT_ADAPTIVE_U && (Slot)(uint32_t)value != value) ||
        (array->layout == SLOT_BYTE && (Slot)(uint8_t)value != value)) {
        // Keep the header stable so every alias sees the new backing store.
        if (array->capacity > SIZE_MAX / sizeof(Slot))
            no_memory();
        Slot *wide = allocate(array->capacity * sizeof(*wide), 0, 0);
        for (size_t i = 0; i < array->size; i++)
            wide[i] = array_load(array, i);
        array->items = wide;
        array->layout = SLOT_WORD;
    }
    if (array->layout == SLOT_BYTE)
        ((uint8_t *)array->items)[index] = (uint8_t)value;
    else if (array->layout >= SLOT_I32)
        ((uint32_t *)array->items)[index] = (uint32_t)value;
    else
        array->items[index] = value;
}

Slot *rs_alloc_struct(size_t fields, uintptr_t *stack) {
    if (fields > SIZE_MAX / sizeof(Slot))
        no_memory();
    collect(stack);
    // Even an empty struct has an allocation-start address. Emitted code
    // initializes all field slots before the collector can run again.
    return allocate((fields ? fields : 1) * sizeof(Slot), fields * ROOT_WORDS, 0);
}

// A schema is consumed even when a field differs, so nested comparisons
// leave the cursor ready for the next field.
static bool slot_equal(const unsigned char **schema, Slot left, Slot right) {
    switch (*(*schema)++) {
    case 'w': return left == right;
    case 's': return compare((Bytes *)(uintptr_t)left, (Bytes *)(uintptr_t)right) == 0;
    case 'f': {
        const Slot null = UINT64_C(0x7ff0000000000001);
        if (left == null || right == null) return left == right;
        return rune_from_bits(left) == rune_from_bits(right);
    }
    case '(': {
        const Slot *x = (const Slot *)(uintptr_t)left;
        const Slot *y = (const Slot *)(uintptr_t)right;
        bool equal = (x == NULL) == (y == NULL);
        for (size_t i = 0; **schema != ')'; i++) {
            bool same = slot_equal(schema, x && y ? x[i] : 0, x && y ? y[i] : 0);
            equal = equal && same;
        }
        (*schema)++;
        return equal;
    }
    }
    abort();
}

static void array_grow(Array *array) {
    if (array->size == array->capacity) {
        if (array->capacity > SIZE_MAX / 2) no_memory();
        array_reserve(array, array->capacity ? array->capacity * 2 : 8);
    }
}

static Slot array_remove(Array *array, size_t index) {
    Slot result = array_load(array, index);
    for (size_t i = index + 1; i < array->size; i++)
        array_store(array, i-1, array_load(array, i));
    array_store(array, --array->size, 0);
    return result;
}

static size_t utf8_width(const unsigned char *p, size_t n, unsigned *rune) {
    unsigned c = p[0];
    *rune = c < 0x80 ? c : 0xfffd;
    if (c < 0xc2 || c > 0xf4)
        return 1;
    size_t width = c < 0xe0 ? 2 : c < 0xf0 ? 3 : 4;
    if (width > n)
        return 1;
    unsigned value = c & (0x7f >> width);
    for (size_t i = 1; i < width; i++) {
        if ((p[i] & 0xc0) != 0x80)
            return 1;
        value = (value << 6) | (p[i] & 0x3f);
    }
    if ((width == 3 && value < 0x800) || (width == 4 && value < 0x10000) ||
        (value >= 0xd800 && value <= 0xdfff) || value > 0x10ffff)
        return 1;
    *rune = value;
    return width;
}

static bool unicode_space(unsigned r) {
    return r == 0x20 || (r >= 9 && r <= 13) || r == 0x85 || r == 0xa0 ||
        r == 0x1680 || (r >= 0x2000 && r <= 0x200a) || r == 0x2028 ||
        r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000;
}

static size_t rune_count(Bytes *text) {
    size_t count = 0;
    for (size_t i = 0; i < text->size; count++) {
        unsigned rune;
        i += utf8_width(text->data + i, text->size - i, &rune);
    }
    return count;
}

static size_t count_matches(Bytes *text, Bytes *needle) {
    if (!needle->size)
        return rune_count(text) + 1;
    size_t count = 0, offset = 0;
    while (offset < text->size) {
        unsigned char *found = memmem(text->data + offset, text->size - offset,
                                      needle->data, needle->size);
        if (!found)
            break;
        offset = (size_t)(found - text->data) + needle->size;
        count++;
    }
    return count;
}

static Array *string_fields(Bytes *text) {
    Array *result = array_new(0, SLOT_REF);
    for (size_t i = 0; i < text->size;) {
        unsigned rune;
        size_t width = utf8_width(text->data + i, text->size - i, &rune);
        if (unicode_space(rune)) {
            i += width;
            continue;
        }
        size_t start = i;
        do {
            i += width;
            if (i == text->size)
                break;
            width = utf8_width(text->data + i, text->size - i, &rune);
        } while (!unicode_space(rune));
        if (result->size == result->capacity)
            array_reserve(result, result->capacity ? result->capacity * 2 : 8);
        result->items[result->size++] = (uintptr_t)copy_bytes(text->data + start, i - start);
    }
    return result;
}

static Bytes *string_join(Array *array, Bytes *separator) {
    size_t gaps = array->size ? array->size - 1 : 0;
    if (gaps && separator->size > SIZE_MAX / gaps)
        no_memory();
    size_t length = gaps * separator->size;
    for (size_t i = 0; i < array->size; i++) {
        Bytes *part = (Bytes *)(uintptr_t)array->items[i];
        if (part->size > SIZE_MAX - length)
            no_memory();
        length += part->size;
    }
    Bytes *result = bytes(length);
    unsigned char *out = result->data;
    for (size_t i = 0; i < array->size; i++) {
        Bytes *part = (Bytes *)(uintptr_t)array->items[i];
        if (i) {
            rune_memcpy(out, separator->data, separator->size);
            out += separator->size;
        }
        rune_memcpy(out, part->data, part->size);
        out += part->size;
    }
    return result;
}

static Bytes *string_replace(Bytes *text, Bytes *needle, Bytes *replacement) {
    size_t count = count_matches(text, needle);
    size_t preserved = text->size - count * needle->size;
    if (count && replacement->size > (SIZE_MAX - preserved) / count)
        no_memory();
    Bytes *result = bytes(preserved + count * replacement->size);
    unsigned char *out = result->data;
    size_t offset = 0;
    for (size_t i = 0; i < count; i++) {
        size_t start = offset;
        if (needle->size) {
            const unsigned char *found = memmem(text->data + offset, text->size - offset,
                                                needle->data, needle->size);
            start = (size_t)(found - text->data);
        } else if (i) {
            unsigned rune;
            start += utf8_width(text->data + offset, text->size - offset, &rune);
        }
        rune_memcpy(out, text->data + offset, start - offset);
        out += start - offset;
        rune_memcpy(out, replacement->data, replacement->size);
        out += replacement->size;
        offset = start + needle->size;
    }
    rune_memcpy(out, text->data + offset, text->size - offset);
    return result;
}

static size_t format_char(char *out, uint32_t cp);

static Bytes *format_value(Slot value, int kind) {
    char text[RUNE_NUMBER_CAP];
    size_t length;
    if (kind == 1)
        length = rune_format_text(text, value ? "true" : "false");
    else if (kind == 0)
        length = rune_format_i64(text, (int64_t)value);
    else if (kind == -5)
        length = format_char(text, (uint32_t)value);
    else if (kind == -6)
        length = rune_format_u64(text, value);
    else
        length = rune_format_float(text, rune_from_bits(value), kind);
    if (length >= sizeof(text)) abort();
    return copy_bytes(text, length);
}

static void trace_bytes(rune_buffer *out, const void *data, size_t length) {
    if (!rune_append(out, data, length)) no_memory();
}

static void trace_text(rune_buffer *out, const char *text) {
    trace_bytes(out, text, strlen(text));
}

static void format_struct_field(rune_buffer *out, const char **schema, Slot payload) {
    int kind = (unsigned char)*(*schema)++;
    if (kind == '{') {
        const char *name = *schema;
        *schema += strlen(name) + 1;
        const Slot *fields = (const Slot *)(uintptr_t)payload;
        if (out && fields) {
            trace_text(out, name);
            trace_text(out, "{");
        } else if (out) {
            trace_text(out, "null");
        }
        for (size_t i = 0; **schema; i++) {
            const char *field = *schema;
            *schema += strlen(field) + 1;
            if (out && fields) {
                if (i) trace_text(out, ", ");
                trace_text(out, field);
                trace_text(out, ": ");
            }
            format_struct_field(fields ? out : NULL, schema, fields ? fields[i] : 0);
        }
        (*schema)++;
        if (out && fields) trace_text(out, "}");
        return;
    }
    if (!out) return;
    kind -= 10;
    char text[RUNE_NUMBER_CAP];
    size_t length = 0;
    if (kind == 0) {
        trace_text(out, "\"");
        const Bytes *value = (const Bytes *)(uintptr_t)payload;
        if (value) trace_bytes(out, value->data, value->size);
        trace_text(out, "\"");
    } else if (kind == -5) {
        trace_text(out, "'");
        if (payload == (Slot)INT64_MIN) trace_text(out, "null");
        else trace_bytes(out, text, format_char(text, (uint32_t)payload));
        trace_text(out, "'");
    } else if (kind == -7 || kind == -8) {
        if (!payload) trace_text(out, "null");
        else if (kind == -7) {
            const Block *object = (const Block *)((uintptr_t)payload - offsetof(Block, data));
            trace_bytes(out, object->object_label->data, object->object_label->size);
        } else {
            const Error *error = (const Error *)(uintptr_t)payload;
            trace_text(out, error_name(error->kind));
            if (error->message->size) {
                trace_text(out, ": ");
                trace_bytes(out, error->message->data, error->message->size);
            }
        }
    } else if (((kind == -4 || kind == -2) && payload == (Slot)INT64_MIN) ||
               (kind > 0 && payload == UINT64_C(0x7ff0000000000001))) {
        trace_text(out, "null");
    } else if (kind == -2) {
        trace_text(out, payload ? "true" : "false");
    } else {
        if (kind == -6) length = rune_format_u64(text, payload);
        else if (kind < 0) length = rune_format_i64(text, (int64_t)payload);
        else length = rune_format_float(text, rune_from_bits(payload), kind);
        trace_bytes(out, text, length);
    }
}

typedef struct { Array *parts; size_t length; } StringBuilder;

static Bytes *replace_pairs(Array *pairs, Bytes *input) {
    rune_buffer out = {0};
    bool previous_empty = false;
    for (size_t offset = 0; offset <= input->size;) {
        bool matched = false;
        for (size_t i = 0; i < pairs->size; i += 2) {
            const Bytes *old = (const Bytes *)(uintptr_t)pairs->items[i];
            if ((!old->size && previous_empty) || old->size > input->size - offset ||
                rune_memcmp(input->data + offset, old->data, old->size) != 0)
                continue;
            const Bytes *replacement = (const Bytes *)(uintptr_t)pairs->items[i+1];
            trace_bytes(&out, replacement->data, replacement->size);
            offset += old->size;
            previous_empty = old->size == 0;
            matched = true;
            break;
        }
        if (matched) continue;
        if (offset == input->size) break;
        unsigned cp;
        size_t width = utf8_width(input->data + offset, input->size - offset, &cp);
        trace_bytes(&out, input->data + offset, width);
        offset += width;
        previous_empty = false;
    }
    Bytes *result = copy_bytes(out.data, out.length);
    rune_free(out.data);
    return result;
}

#include "native_json.h"

enum { SET_WORD, SET_STRING, SET_FLOAT };
typedef struct { Slot key; Slot occupied; } SetEntry;
typedef struct { SetEntry *entries; size_t size, capacity; int layout; } Set;

static Slot set_key(Set *set, Slot value) {
    if (set->layout == SET_FLOAT) {
        Slot magnitude = value & UINT64_C(0x7fffffffffffffff);
        if (!magnitude)
            return 0;
        if (magnitude > UINT64_C(0x7ff0000000000000))
            return UINT64_C(0x7ff8000000000000);
    }
    return value;
}

static SetEntry *set_entry(Set *set, Slot key) {
    Slot hash = key;
    Bytes *str = (Bytes *)(uintptr_t)key;
    if (set->layout == SET_STRING) {
        hash = UINT64_C(14695981039346656037);
        for (size_t i = 0; i < str->size; i++)
            hash = (hash ^ str->data[i]) * UINT64_C(1099511628211);
    }
    hash ^= hash >> 33;
    hash *= UINT64_C(0xff51afd7ed558ccd);
    hash ^= hash >> 33;
    size_t mask = set->capacity - 1;
    for (size_t i = (size_t)hash & mask; ; i = (i + 1) & mask) {
        SetEntry *entry = &set->entries[i];
        if (!entry->occupied || entry->key == key)
            return entry;
        if (set->layout == SET_STRING) {
            Bytes *other = (Bytes *)(uintptr_t)entry->key;
            if (str->size == other->size && !rune_memcmp(str->data, other->data, str->size))
                return entry;
        }
    }
}

static void set_grow(Set *set) {
    SetEntry *previous = set->entries;
    size_t old_capacity = set->capacity;
    if (old_capacity > SIZE_MAX / 2 / sizeof(SetEntry))
        no_memory();
    set->capacity = old_capacity ? old_capacity * 2 : 8;
    size_t bytes = set->capacity * sizeof(SetEntry);
    size_t roots = set->layout == SET_STRING ? bytes / sizeof(uintptr_t) : 0;
    set->entries = allocate(bytes, roots, 0);
    rune_memset(set->entries, 0, bytes);
    for (size_t i = 0; i < old_capacity; i++)
        if (previous[i].occupied)
            *set_entry(set, previous[i].key) = previous[i];
}

static bool set_append(Set *set, Slot value) {
    Slot key = set_key(set, value);
    if (set->capacity && set_entry(set, key)->occupied)
        return false;
    if (set->size >= set->capacity / 2)
        set_grow(set);
    *set_entry(set, key) = (SetEntry){.key = key, .occupied = 1};
    set->size++;
    return true;
}

#ifdef RS_USE_UI_DESKTOP
#include "libc/linux/ui_gl.h"
static RuneUIWindow *ui_window;
static void close_ui_window(void) {
    rune_ui_close_gl(ui_window);
    ui_window = NULL;
}
#endif

#ifdef RS_RAYLIB_SONAME
#include "native_graphics.h"
#endif

#ifdef RS_USE_LIBCRYPTO
#include "native_crypto.h"
#endif

#ifdef RS_USE_MATRIX
#include "native_matrix.h"
#include "native_simd.h"
#endif

// Arguments are in reverse order on the generated stack.
static bool byte_range(Array *array, int64_t start, int64_t length, const Site *site) {
    if (array->layout != SLOT_BYTE) {
        // The VM checks all elements when a byte array crosses the host boundary.
        for (size_t i = 0; i < array->size; i++) {
            if (array_load(array, i) == (Slot)INT64_MIN) {
                fail(site, "operation requires a non-null value");
                rs_pending->kind = 2;
                return false;
            }
        }
    }
    if (start < 0 || length < 0 || (uint64_t)start > array->size ||
        (uint64_t)length > array->size - (size_t)start) {
        fail(site, "byte range out of bounds");
        return false;
    }
    return true;
}

Slot rs_host(int operation, Slot *stack, size_t count, const Site *site) {
    collect((uintptr_t *)stack);
    Slot first = count ? stack[count - 1] : 0;
    Slot second = count > 1 ? stack[count - 2] : 0;
    Bytes *a = (Bytes *)(uintptr_t)first;
    Bytes *b = (Bytes *)(uintptr_t)second;
    switch (operation) {
#ifdef RS_USE_ASYNC
    case ASYNC_SPAWN:
        return async_schedule((uintptr_t)first, 0, (const Site *)(uintptr_t)second);
    case ASYNC_AFTER:
        if ((int64_t)first < 0) {
            fail(site, "delay must be nonnegative");
            rs_pending->kind = 1;
            return 0;
        }
        return async_schedule((uintptr_t)second, (int64_t)first, (const Site *)(uintptr_t)stack[0]);
    case ASYNC_AWAIT: {
        AsyncTask *task = (AsyncTask *)(uintptr_t)first;
        if (task->running) {
            fail(site, "task is already running");
            rs_pending->kind = 3;
            return 0;
        }
        while (!task->done)
            async_next((unsigned)second);
        task->observed = true;
        rs_pending = task->failure;
        return 0;
    }
#endif
#ifdef RS_USE_UI_DESKTOP
    case UI_DESKTOP_CLOSE:
        close_ui_window();
        return 0;
    case UI_DESKTOP_SHOW:
    case UI_DESKTOP_FRAME: {
        int64_t width = (int64_t)second, height = (int64_t)stack[1];
        Array *pixels = (Array *)(uintptr_t)stack[0];
        const char *invalid = NULL;
        if (width <= 0 || height <= 0 || width > 4096 || height > 4096 ||
            pixels->size != (size_t)(width * height * 4))
            invalid = "invalid RGBA frame dimensions or byte count";
        else if (memchr(a->data, 0, a->size))
            invalid = "a window title cannot contain a zero byte";
        if (invalid) {
            fail(site, invalid);
            rs_pending->kind = 3; // ArgumentError
            return 0;
        }
        if (!byte_range(pixels, 0, pixels->size, site)) return 0;
        const uint8_t *data = (const uint8_t *)pixels->items;
        uint8_t *converted = NULL;
        if (pixels->layout != SLOT_BYTE) {
            converted = malloc(pixels->size);
            if (!converted) return fail(site, "cannot allocate an OpenGL upload buffer");
            for (size_t i = 0; i < pixels->size; i++)
                converted[i] = (uint8_t)array_load(pixels, i);
            data = converted;
        }
        const char *error = NULL;
        if (ui_window && operation == UI_DESKTOP_SHOW) {
            free(converted);
            return fail(site, "an OpenGL window is already open");
        }
        if (!ui_window) {
            char *title = malloc(a->size + 1);
            if (!title) {
                free(converted);
                return fail(site, "cannot allocate a window title");
            }
            memcpy(title, a->data, a->size);
            title[a->size] = 0;
            error = rune_ui_open_gl(&ui_window, title, (int)width, (int)height);
            free(title);
            if (!error) {
                static bool exit_registered;
                if (!exit_registered) {
                    atexit(close_ui_window);
                    exit_registered = true;
                }
            }
        }
        char event[64];
        if (!error) {
            do {
                error = rune_ui_frame_gl(ui_window, (int)width, (int)height, data, event);
            } while (!error && operation == UI_DESKTOP_SHOW && strcmp(event, "close") != 0);
            if (error || strcmp(event, "close") == 0) close_ui_window();
        }
        free(converted);
        if (error) return fail(site, error);
        if (operation == UI_DESKTOP_FRAME)
            return (uintptr_t)copy_bytes(event, strlen(event));
        return 0;
    }
#endif
#ifdef RS_RAYLIB_SONAME
    case GFX_RGBA: case GFX_VECTOR: case GFX_OPEN: case GFX_CLOSE:
    case GFX_SHOULD_CLOSE: case GFX_SET_FPS: case GFX_DELTA_TIME:
    case GFX_BEGIN: case GFX_END: case GFX_CLEAR: case GFX_RECTANGLE:
    case GFX_CIRCLE: case GFX_LINE: case GFX_TEXT: case GFX_KEY_DOWN:
    case GFX_MOUSE_POSITION: case GFX_MOUSE_PRESSED: case GFX_MOUSE_DOWN:
        return graphics_host(operation, stack + count, site);
#endif
#ifdef RS_USE_LIBCRYPTO
    case CRYPTO_RANDOM_BYTES: case CRYPTO_RANDOM_TEXT: case CRYPTO_SHA256: case CRYPTO_SHA512:
    case CRYPTO_HMAC: case CRYPTO_VERIFY_HMAC: case CRYPTO_SEAL: case CRYPTO_OPEN:
        return crypto_host(operation, stack + 1, count - 1, site, (const Site *)(uintptr_t)stack[0]);
#endif
#ifdef RS_USE_MATRIX
    case MATRIX_ZEROS: case MATRIX_IDENTITY: case MATRIX_ROWS: case MATRIX_COLS:
    case MATRIX_ADD: case MATRIX_SUB: case MATRIX_SCALE: case MATRIX_MUL: case MATRIX_MUL_VEC:
    case MATRIX_TRANSPOSE: case MATRIX_DET: case MATRIX_INVERSE: case MATRIX_SOLVE: case MATRIX_FORMAT:
    case MATRIX_ADD32: case MATRIX_SUB32: case MATRIX_SCALE32: case MATRIX_MUL32: case MATRIX_MUL_VEC32:
        return matrix_host(operation, first, second, site, (const Site *)(uintptr_t)stack[0]);
    case SIMD_ADD32: case SIMD_SUB32: case SIMD_MUL32: case SIMD_DIV32:
    case SIMD_EQ32: case SIMD_LT32: case SIMD_DOT32: case SIMD_SUM32: case SIMD_MIN32: case SIMD_MAX32:
    case SIMD_SHUFFLE32: case SIMD_EXP32: case SIMD_EXP_APPROX32:
    case SIMD_ADD64: case SIMD_SUB64: case SIMD_MUL64: case SIMD_DIV64:
    case SIMD_EQ64: case SIMD_LT64: case SIMD_DOT64: case SIMD_SUM64: case SIMD_MIN64: case SIMD_MAX64:
    case SIMD_SHUFFLE64: case SIMD_EXP64: case SIMD_EXP_APPROX64:
        return simd_host(operation, (Array *)(uintptr_t)first, (Array *)(uintptr_t)second,
                         site, (const Site *)(uintptr_t)stack[0]);
#endif
    case JSON_PARSE: case JSON_STRINGIFY: case JSON_LENGTH: case JSON_ITEMS:
    case JSON_GET: case JSON_INT: case JSON_FLOAT: case JSON_BOOL:
        return json_host(operation, first, second, site);
    case CONCAT: {
        size_t length = 0;
        for (size_t i = count; i > 0; i--) {
            Bytes *part = (Bytes *)(uintptr_t)stack[i - 1];
            if (part->size > SIZE_MAX - length)
                no_memory();
            length += part->size;
        }
        Bytes *value = bytes(length);
        unsigned char *at = value->data;
        for (size_t i = count; i > 0; i--) {
            Bytes *part = (Bytes *)(uintptr_t)stack[i - 1];
            rune_memcpy(at, part->data, part->size);
            at += part->size;
        }
        return (uintptr_t)value;
    }
    case STATIC_PREPARE: {
        StaticField *field = static_field((size_t)first);
        if (field->state == 1)
            return fail(site, "cyclic static field initialization");
        if (field->state == 2)
            return 1;
        field->state = 1;
        return 0;
    }
    case STATIC_READ:
        return static_field((size_t)first)->value;
    case STATIC_WRITE:
        *static_field((size_t)first) = (StaticField){.value = second, .state = 2};
        return second;
    case STATIC_RESET:
        *static_field((size_t)first) = (StaticField){0};
        return 0;
    case FORMAT_STRUCT: {
        rune_buffer out = {0};
        const char *schema = (const char *)b->data;
        format_struct_field(&out, &schema, first);
        Bytes *result = copy_bytes(out.data, out.length);
        rune_free(out.data);
        return (uintptr_t)result;
    }
    case OBJECT_NEW: {
        size_t fields = count - 1;
        Slot *object = allocate((fields ? fields : 1) * sizeof(Slot), fields * ROOT_WORDS, 0);
        Block *block = (Block *)((char *)object - offsetof(Block, data));
        block->object_label = a; // the label is a static string literal
        for (size_t i = 0; i < fields; i++)
            object[i] = stack[fields - 1 - i];
        return (uintptr_t)object;
    }
    case NEW_ERROR: {
        Error *error = allocate(sizeof(*error), 2, 0);
        *error = (Error){.message = a, .kind = (size_t)stack[0], .id = second};
        return (uintptr_t)error;
    }
    case THROW: {
        Error *error = (Error *)(uintptr_t)first;
        if (!error->diagnostic) {
            const char *name = error_name(error->kind);
            char prefix[32];
            snprintf(prefix, sizeof(prefix), "%s%s", name, error->message->size ? ": " : "");
            Error *reported = render_fault(site, 0, 0, prefix, error->message->data, error->message->size, "");
            error->diagnostic = reported->diagnostic;
        }
        rs_pending = error;
        return 0;
    }
    case ERROR_FIELD: {
        Error *error = (Error *)(uintptr_t)first;
        if (second == 0) return (uintptr_t)error->message;
        if (second == 2) return error->id;
        const char *name = error_name(error->kind);
        return (uintptr_t)copy_bytes(name, strlen(name));
    }
    case SLOT_EQUAL: {
        const Bytes *schema = (const Bytes *)(uintptr_t)stack[0];
        const unsigned char *cursor = schema->data;
        return slot_equal(&cursor, first, second);
    }
    case COMPARE:
        return (Slot)compare(a, b);
    case TIME_SLEEP: {
        if (rune_sleep_ms((int64_t)first) < 0)
            return fail(site, "cannot sleep");
        return 0;
    }
    case TIME_NOW: case TIME_NANO: case TIME_MILLI: case TIME_LAST: {
        int64_t ns = clock_offset + clock_nanos(CLOCK_MONOTONIC);
        if (operation == TIME_NANO) return ns;
        if (operation == TIME_MILLI) return ns / 1000000;
        double seconds = (double)ns / 1e9;
        if (operation == TIME_LAST) {
            double start;
            rune_memcpy(&start, &first, sizeof(start));
            seconds -= start;
        }
        Slot bits;
        rune_memcpy(&bits, &seconds, sizeof(bits));
        return bits;
    }
    case ARGS: {
        size_t length = (size_t)process_argc;
        Array *values = array_new(length, SLOT_REF);
        for (size_t i = 0; i < length; i++)
            values->items[i] = (uintptr_t)copy_bytes(process_argv[i], rune_strlen(process_argv[i]));
        return (uintptr_t)values;
    }
    case PREFIX:
        return a->size >= b->size && rune_memcmp(a->data, b->data, b->size) == 0;
    case IO_ERROR:
        write_bytes(RUNE_STDERR, a->data, a->size);
        write_bytes(RUNE_STDERR, "\n", 1);
        return 0;
    case OPEN: {
        rune_file fd;
        if (rune_memchr(a->data, 0, a->size))
            return fail_bytes(site, "cannot open ", a, ": invalid argument");
        struct stat info;
        if (stat((const char *)a->data, &info) < 0)
            return file_error(site, "open", a, errno);
        if (S_ISDIR(info.st_mode))
            return file_error(site, "open", a, EISDIR);
        do {
            fd = rune_open_read((const char *)a->data);
        } while (fd == RUNE_INVALID && errno == EINTR);
        if (fd == RUNE_INVALID)
            return file_error(site, "open", a, errno);
        Reader *reader = allocate(sizeof(*reader), 1, 0);
        ((Block *)((char *)reader - offsetof(Block, data)))->reader = true;
        reader->path = a;
        reader->fd = fd;
        return (uintptr_t)reader;
    }
    case READ_INPUT:
        return read_chunk(site, NULL, (int64_t)first);
    case READ_FILE:
        return read_chunk(site, (Reader *)(uintptr_t)first, (int64_t)second);
    case STREAM_COMMON_PREFIX: {
        Array *left = (Array *)(uintptr_t)first;
        Array *right = (Array *)(uintptr_t)stack[count - 3];
        int64_t left_start = (int64_t)second, right_start = (int64_t)stack[count - 4];
        int64_t length = (int64_t)stack[count - 5];
        if (!byte_range(left, left_start, length, site) || !byte_range(right, right_start, length, site) || !length)
            return 0;
        if (left->layout == SLOT_BYTE && right->layout == SLOT_BYTE)
            return rune_memprefix((const unsigned char *)left->items + left_start,
                                 (const unsigned char *)right->items + right_start, (size_t)length);
        size_t i = 0;
        while (i < (size_t)length && array_load(left, left_start + i) == array_load(right, right_start + i))
            i++;
        return i;
    }
    case STREAM_COUNT_BYTE: {
        Array *array = (Array *)(uintptr_t)first;
        int64_t start = (int64_t)second, length = (int64_t)stack[count - 3];
        unsigned char value = stack[count - 4];
        if (!byte_range(array, start, length, site) || !length)
            return 0;
        if (array->layout == SLOT_BYTE)
            return rune_memcount((const unsigned char *)array->items + start, value, (size_t)length);
        size_t total = 0;
        for (size_t i = 0; i < (size_t)length; i++)
            total += array_load(array, start + i) == value;
        return total;
    }
    case WRITE: {
        Array *array = (Array *)(uintptr_t)first;
        const unsigned char *data = (const unsigned char *)array->items;
        if (array->layout != SLOT_BYTE) {
            Bytes *copy = bytes(array->size);
            for (size_t i = 0; i < array->size; i++) {
                Slot value = array_load(array, i);
                if (value == (Slot)INT64_MIN) {
                    fail(site, "operation requires a non-null value");
                    rs_pending->kind = 2;
                    return 0;
                }
                copy->data[i] = (unsigned char)value;
            }
            data = copy->data;
        }
        size_t offset = 0;
        while (offset < array->size) {
            ssize_t size = rune_write(RUNE_STDOUT, data + offset, array->size - offset);
            if (size < 0 && errno == EINTR)
                continue;
            if (size <= 0)
                return fail(site, "cannot write standard output");
            offset += (size_t)size;
        }
        return 0;
    }
    case CLOSE: {
        Reader *reader = (Reader *)(uintptr_t)first;
        rune_file fd = reader->fd;
        reader->fd = RUNE_INVALID;
        if (fd != RUNE_INVALID && rune_close(fd) < 0)
            return file_error(site, "close", reader->path, errno);
        return 0;
    }
    case PARSE_FLOAT: {
        double number;
        if (rune_parse_f64(a->data, a->size, &number) != RUNE_OK) {
            Bytes *name = (Bytes *)(uintptr_t)stack[0];
            char suffix[64];
            snprintf(suffix, sizeof(suffix), "\" to '%s': not a number", name->data);
            return fail_bytes(site, "cannot convert \"", a, suffix);
        }
        if (second == 32) number = (float)number;
        Slot raw;
        rune_memcpy(&raw, &number, sizeof(raw));
        return raw;
    }
    case PARSE_SIGNED:
        return parse_signed(site, a, (unsigned)second, (Bytes *)(uintptr_t)stack[0]);
    case STRING_CUT: {
        size_t index = 0;
        while (index <= a->size && (b->size > a->size - index ||
               rune_memcmp(a->data + index, b->data, b->size) != 0))
            index++;
        Slot *result = allocate(3 * sizeof(Slot), 3 * ROOT_WORDS, 0);
        if (index <= a->size) {
            result[0] = (uintptr_t)copy_bytes(a->data, index);
            result[1] = (uintptr_t)copy_bytes(a->data + index + b->size, a->size - index - b->size);
            result[2] = 1;
        } else {
            result[0] = first;
            result[1] = (uintptr_t)bytes(0);
            result[2] = 0;
        }
        return (uintptr_t)result;
    }
    case STRING_BUILDER: {
        StringBuilder *builder = allocate(sizeof(*builder), 1, 0);
        *builder = (StringBuilder){.parts = array_new(0, SLOT_REF)};
        return (uintptr_t)builder;
    }
    case STRING_WRITE: {
        StringBuilder *builder = (StringBuilder *)(uintptr_t)first;
        if (b->size > SIZE_MAX - builder->length) no_memory();
        builder->length += b->size;
        array_grow(builder->parts);
        builder->parts->items[builder->parts->size++] = second;
        return 0;
    }
    case STRING_BUILT: {
        StringBuilder *builder = (StringBuilder *)(uintptr_t)first;
        Bytes *value = bytes(builder->length);
        size_t offset = 0;
        for (size_t i = 0; i < builder->parts->size; i++) {
            const Bytes *part = (const Bytes *)(uintptr_t)builder->parts->items[i];
            rune_memcpy(value->data + offset, part->data, part->size);
            offset += part->size;
        }
        return (uintptr_t)value;
    }
    case STRING_BUILT_LEN:
        return ((StringBuilder *)(uintptr_t)first)->length;
    case STRING_BUILDER_RESET:
        *(StringBuilder *)(uintptr_t)first = (StringBuilder){.parts = array_new(0, SLOT_REF)};
        return 0;
    case STRING_REPLACER: {
        Array *array = (Array *)(uintptr_t)first;
        if (array->size % 2) return fail(site, "replacer needs an even number of strings");
        Array *pairs = array_new(array->size, SLOT_REF);
        rune_memcpy(pairs->items, array->items, array->size * sizeof(Slot));
        return (uintptr_t)pairs;
    }
    case STRING_REPLACE_WITH:
        return (uintptr_t)replace_pairs((Array *)(uintptr_t)first, b);
    case STRING_BYTES: {
        Array *result = array_new(a->size, SLOT_BYTE);
        if (a->size)
            rune_memcpy(result->items, a->data, a->size);
        return (uintptr_t)result;
    }
    case STRING_LEN:
        return a->size;
    case RUNE_COUNT:
        return rune_count(a);
    case STRING_INDEX: {
        if (!b->size)
            return 0;
        unsigned char *found = memmem(a->data, a->size, b->data, b->size);
        return found ? (Slot)(found - a->data) : (Slot)-1;
    }
    case STRING_LAST_INDEX:
        if (b->size <= a->size) {
            for (size_t i = a->size - b->size + 1; i > 0; i--)
                if (!rune_memcmp(a->data + i - 1, b->data, b->size))
                    return i - 1;
        }
        return (Slot)-1;
    case STRING_COUNT:
        return count_matches(a, b);
    case STRING_SUFFIX:
        return a->size >= b->size && !rune_memcmp(a->data + a->size - b->size, b->data, b->size);
    case STRING_FIELDS:
        return (uintptr_t)string_fields(a);
    case STRING_JOIN:
        return (uintptr_t)string_join((Array *)(uintptr_t)first, b);
    case STRING_REPLACE:
        return (uintptr_t)string_replace(a, b, (Bytes *)(uintptr_t)stack[0]);
    case STRING_SLICE: {
        long long start = (long long)second, end = (long long)stack[0], invalid = -1;
        char message[128];
        if (start < 0 || end < start || (Slot)end > a->size) {
            snprintf(message, sizeof(message), "bounds [%lld:%lld] are out of range for a string of %zu bytes",
                     start, end, a->size);
            return fail(site, message);
        }
        if ((size_t)start < a->size && (a->data[start] & 0xc0) == 0x80)
            invalid = start;
        else if ((size_t)end < a->size && (a->data[end] & 0xc0) == 0x80)
            invalid = end;
        if (invalid >= 0) {
            snprintf(message, sizeof(message), "byte offset %lld is inside a character", invalid);
            return fail(site, message);
        }
        return (uintptr_t)copy_bytes(a->data + start, (size_t)(end - start));
    }
    case FORMAT_VALUE:
        return (uintptr_t)format_value(first, (int)second);
    case SET_NEW: {
        Set *set = allocate(sizeof(*set), 1, 0);
        *set = (Set){.layout = (int)first};
        for (size_t i = count - 1; i > 0; i--)
            if (!set_append(set, stack[i - 1]))
                return fail(site, "duplicate value in set");
        return (uintptr_t)set;
    }
    case SET_APPEND:
        if (!set_append((Set *)(uintptr_t)first, second))
            return fail(site, "duplicate value in set");
        return 0;
    case SET_CONTAINS: {
        Set *set = (Set *)(uintptr_t)first;
        return set->capacity && set_entry(set, set_key(set, second))->occupied;
    }
    case ARRAY_NEW: {
        Array *array = array_new(count - 1, first);
        for (size_t i = 0; i < array->size; i++)
            array_store(array, i, stack[count - 2 - i]);
        return (uintptr_t)array;
    }
    case ARRAY_PUSH: {
        Array *array = (Array *)(uintptr_t)first;
        array_grow(array);
        array_store(array, array->size, second);
        array->size++;
        return 0;
    }
    case ARRAY_POP: {
        Array *array = (Array *)(uintptr_t)first;
        if (!array->size) return fail(site, "pop from an empty array");
        return array_remove(array, array->size - 1);
    }
    case ARRAY_INSERT: {
        Array *array = (Array *)(uintptr_t)first;
        long long index = (long long)second;
        if (index < 0 || (Slot)index > array->size) {
            char message[128];
            snprintf(message, sizeof(message), "index %lld is out of range for inserting into an array of length %zu",
                     index, array->size);
            return fail(site, message);
        }
        array_grow(array);
        for (size_t i = array->size; i > (size_t)index; i--)
            array_store(array, i, array_load(array, i-1));
        array->size++;
        array_store(array, (size_t)index, stack[0]);
        return 0;
    }
    case ARRAY_SLICE: {
        Array *array = (Array *)(uintptr_t)first;
        long long lo = (long long)second, hi = (long long)stack[0];
        if (lo < 0 || lo > hi || (Slot)hi > array->size) {
            char message[160];
            snprintf(message, sizeof(message), "slice [%lld, %lld) is out of range for an array of length %zu",
                     lo, hi, array->size);
            return fail(site, message);
        }
        Array *slice = array_new((size_t)(hi - lo), array->layout);
        for (size_t i = 0; i < slice->size; i++)
            array_store(slice, i, array_load(array, (size_t)lo+i));
        return (uintptr_t)slice;
    }
    case ARRAY_REPLACE:
        *(Array *)(uintptr_t)first = *(Array *)(uintptr_t)second;
        return 0;
    case ARRAY_REVERSE: {
        Array *array = (Array *)(uintptr_t)first;
        for (size_t i = 0; i < array->size / 2; i++) {
            size_t j = array->size - 1 - i;
            Slot left = array_load(array, i);
            array_store(array, i, array_load(array, j));
            array_store(array, j, left);
        }
        return 0;
    }
    case ARRAY_SEARCH: {
        Array *array = (Array *)(uintptr_t)first;
        const Bytes *schema = (const Bytes *)(uintptr_t)stack[1];
        for (size_t i = 0; i < array->size; i++) {
            const unsigned char *cursor = schema->data;
            if (slot_equal(&cursor, array_load(array, i), second))
                return stack[0] ? 1 : i;
        }
        return stack[0] ? 0 : (Slot)-1;
    }
    case ARRAY_REMOVE:
    case ARRAY_SET:
    case INDEX: {
        Array *array = (Array *)(uintptr_t)first;
        long long index = (long long)second;
        if (index < 0 || (Slot)index >= array->size) {
            char message[128];
            snprintf(message, sizeof(message), "index %lld is out of range for an array of length %zu",
                     index, array->size);
            return fail(site, message);
        }
        if (operation == ARRAY_SET) {
            array_store(array, index, stack[0]);
            return 0;
        }
        if (operation == ARRAY_REMOVE)
            return array_remove(array, (size_t)index);
        return array_load(array, index);
    }
    }
    abort();
}

static size_t format_char(char *out, uint32_t cp) {
    if (cp < 0x80) {
        out[0] = (char)cp;
        return 1;
    }
    size_t width = cp < 0x800 ? 2 : cp < 0x10000 ? 3 : 4;
    for (size_t i = width - 1; i > 0; i--) {
        out[i] = (char)(0x80 | (cp & 0x3f));
        cp >>= 6;
    }
    out[0] = (char)((0x100 - (0x100 >> width)) | cp);
    return width;
}

// Keep short traces to one write per value, separator included. Strings
// are explicit byte spans and can contain embedded NULs.
void rs_trace_value(int kind, Slot payload, int separator) {
    char text[RUNE_NUMBER_CAP + 1];
    size_t length = 0;
    if (kind == -7 && payload) {
        const Block *block = (const Block *)((uintptr_t)payload - offsetof(Block, data));
        const Bytes *label = block->object_label;
        write_bytes(RUNE_STDOUT, label->data, label->size);
    } else if (kind == -8 && payload) {
        const Error *error = (const Error *)(uintptr_t)payload;
        const char *name = error_name(error->kind);
        write_bytes(RUNE_STDOUT, name, strlen(name));
        if (error->message->size) {
            write_bytes(RUNE_STDOUT, ": ", 2);
            write_bytes(RUNE_STDOUT, error->message->data, error->message->size);
        }
    } else if (kind == -7 || kind == -8) {
        length = rune_format_text(text, "null");
    } else if (kind == 0 && payload) {
        Bytes *s = (Bytes *)(uintptr_t)payload;
        if (s->size > RUNE_NUMBER_CAP)
            write_bytes(RUNE_STDOUT, s->data, s->size);
        else {
            length = s->size;
            rune_memcpy(text, s->data, length);
        }
    } else if (kind == -6) {
        length = rune_format_u64(text, payload);
    } else if (kind == -5 && payload != (Slot)INT64_MIN) {
        length = format_char(text, (uint32_t)payload);
    } else if (((kind == -4 || kind == -5) && payload == (Slot)INT64_MIN) ||
               (kind > 0 && payload == UINT64_C(0x7ff0000000000001))) {
        length = rune_format_text(text, "null");
    } else if (kind == -1 || kind == -4) {
        length = rune_format_i64(text, (int64_t)payload);
    } else if (kind == -2 || kind == 0) {
        length = rune_format_text(text, kind == 0 || payload == (Slot)INT64_MIN
                                 ? "null" : payload ? "true" : "false");
    } else if (kind > 0) {
        length = rune_format_float(text, rune_from_bits(payload), kind);
    }
    text[length++] = (char)separator;
    write_bytes(RUNE_STDOUT, text, length);
}

#if defined(__i386__)
#include "x86.h"
#endif
