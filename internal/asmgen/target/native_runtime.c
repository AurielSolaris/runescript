// Runtime support for the NASM backend's Linux x86-64 glibc target.
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

typedef struct { size_t size; unsigned char data[]; } Bytes;
typedef struct { size_t size; Bytes *items[]; } Strings;
typedef struct { Bytes *path; int fd; } Reader;
typedef struct { Bytes *message; Bytes *diagnostic; } Error;
typedef struct { size_t message_offset; size_t trailer_size; char format[]; } Site;

enum { CONCAT, COMPARE, ARGS, PREFIX, IO_ERROR, OPEN, READ_INPUT,
       READ_FILE, WRITE, CLOSE, INDEX };

// All managed pointers are allocation starts. Only arrays of strings,
// readers and errors have children. The compiler spills live managed
// values to its private stack before calling an allocating runtime helper.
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
        if (block->reader && ((Reader *)block->data)->fd >= 0)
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

void rs_init(int argc, char **argv, uintptr_t *top) {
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
    memcpy(value->data, source, length);
    return value;
}

static Error *error_from_report(const Site *site, const char *report, size_t length) {
    const char *message = report + site->message_offset;
    Error *error = allocate(sizeof(*error), 2, 0);
    error->message = copy_bytes(message, length - site->message_offset - site->trailer_size);
    error->diagnostic = copy_bytes(report, length);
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

static uintptr_t fail_path_with_nul(const Site *site, const char *op, Bytes *path) {
    char *report;
    int length = asprintf(&report, site->format, "\001");
    if (length < 0)
        no_memory();
    // Format the diagnostic around the binary path so printf cannot
    // truncate the RuneScript string at its embedded NUL.
    const char *slot = strchr(report + site->message_offset, '\001');
    size_t prefix = (size_t)(slot - report);
    char before[32];
    size_t before_length = (size_t)snprintf(before, sizeof(before), "cannot %s ", op);
    const char after[] = ": invalid argument";
    size_t total = (size_t)length - 1 + before_length + path->size + sizeof(after) - 1;
    Bytes *binary = bytes(total);
    unsigned char *at = binary->data;
    memcpy(at, report, prefix);
    at += prefix;
    memcpy(at, before, before_length);
    at += before_length;
    memcpy(at, path->data, path->size);
    at += path->size;
    memcpy(at, after, sizeof(after) - 1);
    at += sizeof(after) - 1;
    memcpy(at, slot + 1, (size_t)length - prefix - 1);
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

static uintptr_t read_chunk(const Site *site, Reader *reader, long limit) {
    if (reader && reader->fd < 0) {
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
    if ((size_t)limit < cap)
        cap = (size_t)limit;
    Bytes *value = bytes(cap);
    ssize_t size;
    do {
        size = read(reader ? reader->fd : STDIN_FILENO, value->data, cap);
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
    int order = memcmp(a->data, b->data, length);
    if (order != 0)
        return order;
    return (a->size > b->size) - (a->size < b->size);
}

// Arguments are in reverse order on the generated stack.
uintptr_t rs_host(int operation, uintptr_t *stack, size_t count, const Site *site) {
    collect(stack);
    uintptr_t first = count ? stack[count - 1] : 0;
    uintptr_t second = count > 1 ? stack[count - 2] : 0;
    Bytes *a = (Bytes *)first;
    Bytes *b = (Bytes *)second;
    switch (operation) {
    case CONCAT: {
        size_t length = 0;
        for (size_t i = count; i > 0; i--) {
            Bytes *part = (Bytes *)stack[i - 1];
            if (part->size > SIZE_MAX - length)
                no_memory();
            length += part->size;
        }
        Bytes *value = bytes(length);
        unsigned char *at = value->data;
        for (size_t i = count; i > 0; i--) {
            Bytes *part = (Bytes *)stack[i - 1];
            memcpy(at, part->data, part->size);
            at += part->size;
        }
        return (uintptr_t)value;
    }
    case COMPARE:
        return (uintptr_t)(long)compare(a, b);
    case ARGS: {
        size_t length = (size_t)process_argc;
        Strings *values = allocate(sizeof(*values) + length * sizeof(Bytes *), length, 1);
        values->size = length;
        for (size_t i = 0; i < length; i++)
            values->items[i] = copy_bytes(process_argv[i], strlen(process_argv[i]));
        return (uintptr_t)values;
    }
    case PREFIX:
        return a->size >= b->size && memcmp(a->data, b->data, b->size) == 0;
    case IO_ERROR:
        fwrite(a->data, 1, a->size, stderr);
        fputc('\n', stderr);
        return 0;
    case OPEN: {
        int fd;
        if (memchr(a->data, 0, a->size))
            return fail_path_with_nul(site, "open", a);
        struct stat info;
        if (stat((const char *)a->data, &info) < 0)
            return file_error(site, "open", a, errno);
        if (S_ISDIR(info.st_mode))
            return file_error(site, "open", a, EISDIR);
        do {
            fd = open((const char *)a->data, O_RDONLY | O_CLOEXEC);
        } while (fd < 0 && errno == EINTR);
        if (fd < 0)
            return file_error(site, "open", a, errno);
        Reader *reader = allocate(sizeof(*reader), 1, 0);
        ((Block *)((char *)reader - offsetof(Block, data)))->reader = true;
        reader->path = a;
        reader->fd = fd;
        return (uintptr_t)reader;
    }
    case READ_INPUT:
        return read_chunk(site, NULL, (long)first);
    case READ_FILE:
        return read_chunk(site, (Reader *)first, (long)second);
    case WRITE: {
        size_t offset = 0;
        while (offset < a->size) {
            ssize_t size = write(STDOUT_FILENO, a->data + offset, a->size - offset);
            if (size < 0 && errno == EINTR)
                continue;
            if (size <= 0)
                return fail(site, "cannot write standard output");
            offset += (size_t)size;
        }
        return 0;
    }
    case CLOSE: {
        Reader *reader = (Reader *)first;
        int fd = reader->fd;
        reader->fd = -1;
        if (fd >= 0 && close(fd) < 0)
            return file_error(site, "close", reader->path, errno);
        return 0;
    }
    case INDEX: {
        Strings *array = (Strings *)first;
        long index = (long)second;
        if (index < 0 || (size_t)index >= array->size) {
            char message[128];
            snprintf(message, sizeof(message), "index %ld is out of range for an array of length %zu",
                     index, array->size);
            return fail(site, message);
        }
        return (uintptr_t)array->items[index];
    }
    }
    abort();
}
