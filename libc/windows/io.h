#pragma once
#include <windows.h>
#include <errno.h>
#include "../alloc.h"
#include <stdint.h>

typedef HANDLE rune_file;
#define RUNE_INVALID INVALID_HANDLE_VALUE
#define RUNE_STDIN GetStdHandle(STD_INPUT_HANDLE)
#define RUNE_STDOUT GetStdHandle(STD_OUTPUT_HANDLE)
#define RUNE_STDERR GetStdHandle(STD_ERROR_HANDLE)

static inline int rune_io_error(DWORD code) {
    switch (code) {
    case ERROR_FILE_NOT_FOUND: case ERROR_PATH_NOT_FOUND: errno = ENOENT; break;
    case ERROR_SHARING_VIOLATION: case ERROR_ACCESS_DENIED: errno = EACCES; break;
    case ERROR_INVALID_HANDLE: errno = EBADF; break;
    case ERROR_BROKEN_PIPE: case ERROR_NO_DATA: errno = EPIPE; break;
    case ERROR_DISK_FULL: errno = ENOSPC; break;
    case ERROR_INVALID_NAME: errno = EINVAL; break;
    default: errno = EIO;
    }
    return -1;
}

static inline rune_file rune_open_read(const char *path) {
    int n = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path, -1, NULL, 0);
    if (!n || (size_t)n > SIZE_MAX / sizeof(WCHAR)) {
        errno = EINVAL;
        return RUNE_INVALID;
    }
    WCHAR *wide = rune_malloc((size_t)n * sizeof(*wide));
    if (!wide) {
        errno = ENOMEM;
        return RUNE_INVALID;
    }
    if (!MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, path, -1, wide, n)) {
        rune_free(wide);
        errno = EINVAL;
        return RUNE_INVALID;
    }
    HANDLE h = CreateFileW(wide, GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE,
                           NULL, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, NULL);
    DWORD error = GetLastError();
    rune_free(wide);
    if (h == RUNE_INVALID)
        rune_io_error(error);
    return h;
}

static inline intptr_t rune_read(rune_file fd, void *data, size_t n) {
    DWORD got = 0;
    if (ReadFile(fd, data, n > INT32_MAX ? INT32_MAX : (DWORD)n, &got, NULL))
        return got;
    DWORD error = GetLastError();
    if (error == ERROR_BROKEN_PIPE || error == ERROR_HANDLE_EOF)
        return 0;
    if (error == ERROR_MORE_DATA && got)
        return got;
    return rune_io_error(error);
}

static inline intptr_t rune_write(rune_file fd, const void *data, size_t n) {
    DWORD sent = 0;
    if (WriteFile(fd, data, n > INT32_MAX ? INT32_MAX : (DWORD)n, &sent, NULL))
        return sent;
    return rune_io_error(GetLastError());
}

static inline int rune_close(rune_file fd) {
    return CloseHandle(fd) ? 0 : rune_io_error(GetLastError());
}

static inline int rune_sleep_ms(int64_t ms) {
    while (ms > 0) {
        DWORD chunk = ms > INT32_MAX ? INT32_MAX : (DWORD)ms;
        Sleep(chunk);
        ms -= chunk;
    }
    return 0;
}
