#pragma once
#include <errno.h>
#include <fcntl.h>
#include <sys/syscall.h>
#include <unistd.h>

typedef int rune_file;
#define RUNE_INVALID (-1)
#define RUNE_STDIN STDIN_FILENO
#define RUNE_STDOUT STDOUT_FILENO
#define RUNE_STDERR STDERR_FILENO

// Kernel returns -errno. Keep interruption and short I/O visible to callers.
static inline long rune_syscall3(long nr, long a, long b, long c) {
    long result;
#if defined(__x86_64__)
    __asm__ volatile("syscall" : "=a"(result)
        : "a"(nr), "D"(a), "S"(b), "d"(c) : "rcx", "r11", "memory", "cc");
#elif defined(__i386__)
    __asm__ volatile("int $0x80" : "=a"(result)
        : "a"(nr), "b"(a), "c"(b), "d"(c) : "memory", "cc");
#else
#error Unsupported Linux CPU
#endif
    if ((unsigned long)result >= (unsigned long)-4095) {
        errno = (int)-result;
        return -1;
    }
    return result;
}

static inline rune_file rune_open_read(const char *path) {
    // Linux x86 kernel values are available even in strict C translation units.
    enum { at_fdcwd = -100, read_only = 0, close_on_exec = 02000000 };
#if defined(__i386__)
    const long large_file = 00100000;
#else
    const long large_file = 0;
#endif
    return (int)rune_syscall3(SYS_openat, at_fdcwd, (long)path, read_only | close_on_exec | large_file);
}

static inline ssize_t rune_read(rune_file fd, void *data, size_t n) {
    return rune_syscall3(SYS_read, fd, (long)data, n);
}

static inline ssize_t rune_write(rune_file fd, const void *data, size_t n) {
    return rune_syscall3(SYS_write, fd, (long)data, n);
}

static inline int rune_close(rune_file fd) {
    return (int)rune_syscall3(SYS_close, fd, 0, 0);
}

// SYS_nanosleep uses two native longs even with a time64 C library.
// Bound each relative interval so it fits on i386 as well.
#include <stdint.h>
#include <time.h>
static inline int rune_sleep_ms(int64_t ms) {
    while (ms > 0) {
        long chunk = ms > 86400000 ? 86400000 : (long)ms;
        long delay[2] = {chunk / 1000, (chunk % 1000) * 1000000};
        while (rune_syscall3(SYS_nanosleep, (long)delay, (long)delay, 0) < 0)
            if (errno != EINTR)
                return -1;
        ms -= chunk;
    }
    return 0;
}
