#pragma once
#include <sys/types.h>
#include <fcntl.h>
#include <unistd.h>

// BSD kernels do not share syscall numbers. Use each system's ABI stubs.
typedef int rune_file;
#define RUNE_INVALID (-1)
#define RUNE_STDIN STDIN_FILENO
#define RUNE_STDOUT STDOUT_FILENO
#define RUNE_STDERR STDERR_FILENO

static inline rune_file rune_open_read(const char *path) {
    return open(path, O_RDONLY | O_CLOEXEC);
}
static inline ssize_t rune_read(rune_file fd, void *data, size_t n) {
    return read(fd, data, n);
}
static inline ssize_t rune_write(rune_file fd, const void *data, size_t n) {
    return write(fd, data, n);
}
static inline int rune_close(rune_file fd) {
    return close(fd);
}

#include <errno.h>
#include <stdint.h>
#include <time.h>
static inline int rune_sleep_ms(int64_t ms) {
    if (ms <= 0) return 0;
    struct timespec delay = {ms / 1000, (ms % 1000) * 1000000};
    while (nanosleep(&delay, &delay) < 0)
        if (errno != EINTR) return -1;
    return 0;
}
