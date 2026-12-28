#pragma once
#include <stddef.h>
#include <stdint.h>

#if defined(_WIN32)
#include <windows.h>
static inline void *rune_map(size_t bytes) {
    return VirtualAlloc(NULL, bytes, MEM_RESERVE | MEM_COMMIT, PAGE_READWRITE);
}
static inline void rune_unmap(void *base, size_t bytes) {
    (void)bytes;
    VirtualFree(base, 0, MEM_RELEASE);
}
#elif defined(__linux__)
#include <sys/mman.h>
#include "linux/io.h"
static inline void *rune_map(size_t bytes) {
    // Linux x86 MAP_ANONYMOUS, including when libc hides the extension.
    enum { anonymous = 0x20 };
    long result;
#if defined(__x86_64__)
    register long flags __asm__("r10") = MAP_PRIVATE | anonymous;
    register long fd __asm__("r8") = -1;
    register long offset __asm__("r9") = 0;
    __asm__ volatile("syscall"
                     : "=a"(result)
                     : "a"(SYS_mmap), "D"(0L), "S"(bytes), "d"(PROT_READ | PROT_WRITE), "r"(flags),
                       "r"(fd), "r"(offset)
                     : "rcx", "r11", "memory", "cc");
    if ((unsigned long)result >= (unsigned long)-4095) {
        errno = (int)-result;
        return NULL;
    }
#else
    // The i386 mmap syscall takes a pointer to six packed native words.
    unsigned long args[] = {0, bytes, PROT_READ | PROT_WRITE, MAP_PRIVATE | anonymous, -1UL, 0};
    result = rune_syscall3(SYS_mmap, (long)args, 0, 0);
    if (result == -1) return NULL;
#endif
    return (void *)result;
}
static inline void rune_unmap(void *base, size_t bytes) {
    rune_syscall3(SYS_munmap, (long)base, bytes, 0);
}
#else
#include <sys/mman.h>
static inline void *rune_map(size_t bytes) {
    void *p = mmap(NULL, bytes, PROT_READ | PROT_WRITE, MAP_ANON | MAP_PRIVATE, -1, 0);
    return p == MAP_FAILED ? NULL : p;
}
static inline void rune_unmap(void *base, size_t bytes) { munmap(base, bytes); }
#endif
