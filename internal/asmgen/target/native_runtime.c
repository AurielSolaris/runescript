// Runtime support for the NASM backend's Linux x86 and x86-64 glibc target.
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

#include "libc/rune.h"

// Values always occupy eight bytes. Object headers and GC roots use native
// pointers, including on ILP32 where a value spans two pointer words.
typedef uint64_t Slot;
#define ROOT_WORDS (sizeof(Slot) / sizeof(uintptr_t))
typedef struct { size_t size; unsigned char data[]; } Bytes;
// Keep in sync with arrayLayout in host.go. Only REF slots are GC roots.
enum { SLOT_WORD, SLOT_REF, SLOT_I32, SLOT_U32, SLOT_ADAPTIVE };
typedef struct { size_t size; Slot *items; size_t capacity; uint8_t layout; } Array;
// Direct array and string operations in host.go use these offsets.
_Static_assert(offsetof(Array, size) == 0 && offsetof(Array, items) == sizeof(void *) &&
               offsetof(Array, layout) == 3 * sizeof(void *), "unexpected array layout");
_Static_assert(offsetof(Bytes, size) == 0 && offsetof(Bytes, data) == sizeof(void *),
               "unexpected string layout");
typedef struct { Bytes *path; rune_file fd; } Reader;
typedef struct { Bytes *message; Bytes *diagnostic; size_t kind; } Error;
typedef struct { size_t message_offset; size_t trailer_size; size_t kind; char format[]; } Site;

enum { CONCAT, COMPARE, ARGS, PREFIX, IO_ERROR, OPEN, READ_INPUT,
       READ_FILE, WRITE, CLOSE, INDEX, PARSE_SIGNED, ARRAY_NEW, ARRAY_PUSH, ARRAY_SET,
       STRING_LEN, RUNE_COUNT, STRING_INDEX, STRING_LAST_INDEX, STRING_COUNT, STRING_SUFFIX,
       STRING_FIELDS, STRING_JOIN, STRING_REPLACE, STRING_SLICE, FORMAT_VALUE, JSON_PARSE, JSON_STRINGIFY, JSON_LENGTH, JSON_ITEMS,
       JSON_GET, JSON_INT, JSON_FLOAT, JSON_BOOL, TIME_NOW, TIME_NANO, TIME_MILLI, TIME_SLEEP, TIME_LAST };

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
    uintptr_t data[];
} Block;

static Block *blocks;
static size_t live_bytes;
static size_t collect_at = 2 << 20;
static uintptr_t *stack_top;
static int process_argc;
static char **process_argv;
Error *rs_pending;

static void no_memory(void) {
    fputs("runescript: native runtime out of memory\n", stderr);
    exit(1);
}

static void *allocate(size_t size, size_t pointers, size_t offset) {
    if (size > SIZE_MAX - sizeof(Block) || live_bytes > SIZE_MAX - size)
        no_memory();
    Block *block = malloc(sizeof(Block) + size);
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

static void collect(uintptr_t *stack) {
    if (live_bytes < collect_at)
        return;
    size_t count = 0;
    for (Block *b = blocks; b; b = b->next)
        count++;
    Block **index = malloc(count * sizeof(*index));
    if (!index)
        no_memory();
    size_t i = 0;
    for (Block *b = blocks; b; b = b->next)
        index[i++] = b;
    qsort(index, count, sizeof(*index), compare_address);
    for (uintptr_t *word = stack; word < stack_top; word++)
        mark(*word, index, count);
    // The standard I/O environment owns open readers until explicit close
    // or process exit, even if the program has dropped its last reference.
    for (Block *block = blocks; block; block = block->next)
        if (block->reader && ((Reader *)block->data)->fd != RUNE_INVALID)
            mark((uintptr_t)block->data, index, count);
    free(index);

    Block **link = &blocks;
    while (*link) {
        Block *block = *link;
        if (block->marked) {
            block->marked = false;
            link = &block->next;
        } else {
            live_bytes -= block->size;
            *link = block->next;
            free(block);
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
    setvbuf(stdout, NULL, _IONBF, 0);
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
    return error;
}

Error *rs_make_fault(const Site *site, uintptr_t *stack, long a, long b, const char *c) {
    collect(stack);
    int size = snprintf(NULL, 0, site->format, a, b, c);
    if (size < 0)
        no_memory();
    char *report = malloc((size_t)size + 1);
    if (!report)
        no_memory();
    snprintf(report, (size_t)size + 1, site->format, a, b, c);
    Error *error = error_from_report(site, report, (size_t)size);
    free(report);
    return error;
}

_Noreturn void rs_uncaught(Error *error) {
    fwrite(error->diagnostic->data, 1, error->diagnostic->size, stderr);
    exit(1);
}

static uintptr_t fail(const Site *site, const char *message) {
    char *report;
    int length = asprintf(&report, site->format, message);
    if (length < 0)
        no_memory();
    rs_pending = error_from_report(site, report, (size_t)length);
    free(report);
    return 0;
}

static uintptr_t fail_bytes(const Site *site, const char *before, Bytes *value, const char *after) {
    char *report;
    int length = asprintf(&report, site->format, "\001");
    if (length < 0)
        no_memory();
    // Insert the exact RuneScript bytes, including any embedded NUL.
    const char *slot = rune_strchr(report + site->message_offset, '\001');
    size_t prefix = (size_t)(slot - report);
    size_t before_length = rune_strlen(before), after_length = rune_strlen(after);
    size_t total = (size_t)length - 1 + before_length + value->size + after_length;
    Bytes *binary = bytes(total);
    unsigned char *at = binary->data;
    rune_memcpy(at, report, prefix);
    at += prefix;
    rune_memcpy(at, before, before_length);
    at += before_length;
    rune_memcpy(at, value->data, value->size);
    at += value->size;
    rune_memcpy(at, after, after_length);
    at += after_length;
    rune_memcpy(at, slot + 1, (size_t)length - prefix - 1);
    rs_pending = error_from_report(site, (const char *)binary->data, total);
    free(report);
    return 0;
}

static uintptr_t file_error(const Site *site, const char *op, Bytes *path, int err) {
    char *message;
    const char *reason = strerror(err);
    int first = reason[0];
    if (first >= 'A' && first <= 'Z')
        first += 'a' - 'A';
    if (asprintf(&message, "cannot %s %s: %c%s", op, path->data, first, reason + 1) < 0)
        no_memory();
    uintptr_t result = fail(site, message);
    free(message);
    return result;
}

static uintptr_t read_chunk(const Site *site, Reader *reader, int64_t limit) {
    if (reader && reader->fd == RUNE_INVALID) {
        char *message;
        if (asprintf(&message, "cannot read %s: reader is closed", reader->path->data) < 0)
            no_memory();
        uintptr_t result = fail(site, message);
        free(message);
        return result;
    }
    if (limit <= 0)
        return fail(site, "byte count must be positive");
    // Stream reads are allowed to return any available nonempty chunk
    // up to limit. Match the reference reader's maximum buffer size.
    size_t cap = reader ? 65536 : 4096;
    if ((Slot)limit < cap)
        cap = (size_t)limit;
    Bytes *value = bytes(cap);
    ssize_t size;
    do {
        size = rune_read(reader ? reader->fd : RUNE_STDIN, value->data, cap);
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
    size_t width = array->layout >= SLOT_I32 ? sizeof(uint32_t) : sizeof(Slot);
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
    if (array->layout == SLOT_U32)
        return ((uint32_t *)array->items)[index];
    if (array->layout == SLOT_I32 || array->layout == SLOT_ADAPTIVE)
        return (Slot)(int64_t)((int32_t *)array->items)[index];
    return array->items[index];
}

static void array_store(Array *array, size_t index, Slot value) {
    if (array->layout == SLOT_ADAPTIVE && (Slot)(int64_t)(int32_t)value != value) {
        // Keep the header stable so every alias sees the new backing store.
        if (array->capacity > SIZE_MAX / sizeof(Slot))
            no_memory();
        Slot *wide = allocate(array->capacity * sizeof(*wide), 0, 0);
        for (size_t i = 0; i < array->size; i++)
            wide[i] = array_load(array, i);
        array->items = wide;
        array->layout = SLOT_WORD;
    }
    if (array->layout >= SLOT_I32)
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

static void trace_float(FILE *out, double value, int bits);

static Bytes *format_value(Slot value, int kind) {
    char *text = NULL;
    size_t length = 0;
    FILE *out = open_memstream(&text, &length);
    if (!out)
        no_memory();
    if (kind == 1)
        fputs(value ? "true" : "false", out);
    else if (kind == 0)
        fprintf(out, "%lld", (long long)value);
    else {
        double number;
        rune_memcpy(&number, &value, sizeof(number));
        trace_float(out, number, kind);
    }
    if (fclose(out))
        no_memory();
    Bytes *result = copy_bytes(text, length);
    free(text);
    return result;
}

#include "native_json.h"

// Arguments are in reverse order on the generated stack.
Slot rs_host(int operation, Slot *stack, size_t count, const Site *site) {
    collect((uintptr_t *)stack);
    Slot first = count ? stack[count - 1] : 0;
    Slot second = count > 1 ? stack[count - 2] : 0;
    Bytes *a = (Bytes *)(uintptr_t)first;
    Bytes *b = (Bytes *)(uintptr_t)second;
    switch (operation) {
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
        fwrite(a->data, 1, a->size, stderr);
        fputc('\n', stderr);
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
    case WRITE: {
        size_t offset = 0;
        while (offset < a->size) {
            ssize_t size = rune_write(RUNE_STDOUT, a->data + offset, a->size - offset);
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
    case PARSE_SIGNED:
        return parse_signed(site, a, (unsigned)second, (Bytes *)(uintptr_t)stack[0]);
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
    case ARRAY_NEW: {
        Array *array = array_new(count - 1, first);
        for (size_t i = 0; i < array->size; i++)
            array_store(array, i, stack[count - 2 - i]);
        return (uintptr_t)array;
    }
    case ARRAY_PUSH: {
        Array *array = (Array *)(uintptr_t)first;
        if (array->size == array->capacity) {
            size_t capacity = array->capacity ? array->capacity * 2 : 8;
            array_reserve(array, capacity);
        }
        array_store(array, array->size, second);
        array->size++;
        return 0;
    }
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
        return array_load(array, index);
    }
    }
    abort();
}

// For each precision, the correctly rounded decimal is the closest
// candidate. If it misses the rounding interval, at most one neighbour
// can be inside that interval.
static void trace_float(FILE *out, double value, int bits) {
    if (value != value) {
        fputs("NaN", out);
        return;
    }
    if (value > __DBL_MAX__ || value < -__DBL_MAX__) {
        fputs(value < 0 ? "-Infinity" : "Infinity", out);
        return;
    }
    if (value == 0) {
        fputc('0', out);
        return;
    }
    if (value < 0) {
        fputc('-', out);
        value = -value;
    }
    char candidate[48], digits[24];
    int n = 0, length = 0;
    static const int adjustments[] = {0, -1, 1};
    for (int precision = 1; precision <= (bits == 32 ? 9 : 17); precision++) {
        snprintf(candidate, sizeof(candidate), "%.*e", precision - 1, value);
        char *exponent = rune_strchr(candidate, 'e');
        int64_t power;
        if (rune_parse_i64((unsigned char *)exponent + 1, rune_strlen(exponent + 1), &power) != RUNE_OK)
            abort();
        int scale = (int)power - precision + 1;
        long long mantissa = 0;
        for (const char *p = candidate; p < exponent; p++)
            if (*p != '.')
                mantissa = mantissa * 10 + *p - '0';
        for (size_t i = 0; i < sizeof(adjustments) / sizeof(adjustments[0]); i++) {
            long long adjusted = mantissa + adjustments[i];
            if (adjusted <= 0)
                continue;
            snprintf(candidate, sizeof(candidate), "%llde%d", adjusted, scale);
            double parsed = strtod(candidate, NULL);
            if (bits == 32)
                parsed = (double)(float)parsed;
            if (parsed == value) {
                length = snprintf(digits, sizeof(digits), "%lld", adjusted);
                n = length + scale;
                while (length > 1 && digits[length - 1] == '0')
                    length--;
                goto print;
            }
        }
    }
    abort();
print:
    if (0 < n && n <= 21) {
        int leading = n < length ? n : length;
        fwrite(digits, 1, (size_t)leading, out);
        for (int i = length; i < n; i++)
            fputc('0', out);
        if (n < length) {
            fputc('.', out);
            fwrite(digits + n, 1, (size_t)(length - n), out);
        }
    } else if (-6 < n && n <= 0) {
        fputs("0.", out);
        for (int i = 0; i < -n; i++)
            fputc('0', out);
        fwrite(digits, 1, (size_t)length, out);
    } else {
        fputc(digits[0], out);
        if (length > 1) {
            fputc('.', out);
            fwrite(digits + 1, 1, (size_t)(length - 1), out);
        }
        fprintf(out, "e%+d", n - 1);
    }
}

void rs_trace_value(int bits, Slot payload, int separator) {
    if (bits == 0) {
        Bytes *string = (Bytes *)(uintptr_t)payload;
        if (string)
            fwrite(string->data, 1, string->size, stdout);
        else
            fputs("null", stdout);
    } else {
        double value;
        rune_memcpy(&value, &payload, sizeof(value));
        trace_float(stdout, value, bits);
    }
    fputc(separator, stdout);
}

#if defined(__i386__)
#include "x86.h"
#endif
