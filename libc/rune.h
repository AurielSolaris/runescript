#pragma once
#include "memory.h"
#include "decimal.h"
#if defined(_WIN32)
#include "windows/io.h"
#elif defined(__linux__)
#include "linux/io.h"
#elif defined(__FreeBSD__) || defined(__NetBSD__) || defined(__OpenBSD__) || defined(__DragonFly__)
#include "bsd/io.h"
#else
#error Unsupported Rune libc platform
#endif
