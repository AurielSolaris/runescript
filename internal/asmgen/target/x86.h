// i386 returns a Slot in EDX:EAX. Helpers receive a pointer to the live
// RuneScript stack, with the right operand first.
static uint64_t magnitude(int64_t x) {
    return x < 0 ? 0 - (uint64_t)x : (uint64_t)x;
}

// i386 lacks a native 128-bit integer. Only the cold overflow path needs
// the full decimal product (up to 38 digits).
static void exact_product(char *out, int64_t a, int64_t b) {
    unsigned digits[40] = {0};
    uint64_t x = magnitude(a);
    for (unsigned i = 0; x; i++, x /= 10) {
        uint64_t y = magnitude(b);
        for (unsigned j = i; y; j++, y /= 10)
            digits[j] += (x % 10) * (y % 10);
    }
    for (int i = 0; i < 39; i++) {
        digits[i+1] += digits[i] / 10;
        digits[i] %= 10;
    }
    int i = 39;
    while (i > 0 && !digits[i]) i--;
    if ((a < 0) != (b < 0)) *out++ = '-';
    do { *out++ = '0' + digits[i]; } while (i--);
    *out = 0;
}

static bool fits(int64_t n, int width) {
    if (width == 64) return true;
    if (width < 0) return (uint64_t)n < (UINT64_C(1) << -width);
    int64_t limit = INT64_C(1) << (width - 1);
    return n >= -limit && n < limit;
}

Slot rs_integer(const Slot *stack, int op, int width, const Site *site) {
    long long b = stack[0], a = op ? stack[1] : 0, value = 0;
    bool overflow = false;
    char exact[48];
    switch (op) {
    case 0:
        if (fits(b, width)) return b;
        break;
    case '+': overflow = __builtin_add_overflow(a,b,&value); break;
    case '-': overflow = __builtin_sub_overflow(a,b,&value); break;
    case '*': overflow = __builtin_mul_overflow(a,b,&value); break;
    case '/': case '%':
        if (b == -1 && a == INT64_MIN)
            overflow = op == '/';
        else
            value = op == '/' ? a / b : a % b;
        break;
    default: abort();
    }
    if (op) {
        if (!overflow && fits(value,width)) return value;
        if (!overflow)
            rune_format_i64(exact, value);
        else if (op == '*')
            exact_product(exact, a, b);
        else if (op == '/')
            rune_format_text(exact, "9223372036854775808");
        else if ((uint64_t)value == 0)
            rune_format_text(exact, "-18446744073709551616");
        else {
            if (a < 0) exact[0] = '-';
            rune_format_u64(exact + (a < 0), a < 0 ? 0 - (uint64_t)value : (uint64_t)value);
        }
    }
    rs_pending = render_fault(site, op ? a : b, b, "", op ? exact : "", SIZE_MAX, "");
    return 0;
}

#ifndef __SSE2__
static double x87_float(double x, double y, int op) {
    long double extended;
    unsigned short saved, status;
    __asm__ volatile("fnstcw %0" : "=m"(saved));
    // Compute at extended precision toward zero. Sticky inexact makes the
    // last significand bit odd before rounding to binary64. This avoids
    // double rounding, including when the binary64 result is subnormal.
    unsigned short control = saved | 0x0f3f;
    __asm__ volatile("fnclex; fldcw %0" :: "m"(control));
#define RS_X87_BINARY(instruction) \
    __asm__ volatile("fldl %1; " instruction " %2; fstpt %0" \
                     : "=m"(extended) : "m"(y), "m"(x) : "st")
    switch (op) {
    case '+': RS_X87_BINARY("faddl"); break;
    case '-': RS_X87_BINARY("fsubl"); break;
    case '*': RS_X87_BINARY("fmull"); break;
    case '/': RS_X87_BINARY("fdivl"); break;
    case 's':
        __asm__ volatile("fldl %1; fsqrt; fstpt %0"
                         : "=m"(extended) : "m"(x) : "st");
        break;
    default: abort();
    }
#undef RS_X87_BINARY
    __asm__ volatile("fnstsw %0; fnclex; fldcw %1" : "=a"(status) : "m"(saved));
    if (status & 0x20) ((unsigned char *)&extended)[0] |= 1;
    volatile double rounded = (double)extended;
    return rounded;
}
#endif

Slot rs_float(const Slot *stack, int op, int width, int unused) {
    (void)unused;
    double x, y;
    rune_memcpy(&x, stack, 8);
    if (op == 'i') {
        volatile double rounded = (double)(int64_t)stack[0];
        x = rounded;
    } else if (op) {
#ifndef __SSE2__
        y = 0;
        if (op != 's') rune_memcpy(&y, stack+1, 8);
        x = x87_float(x, y, op);
#else
        rune_memcpy(&y, stack+1, 8);
        switch (op) {
        case '+': x = y + x; break;
        case '-': x = y - x; break;
        case '*': x = y * x; break;
        case '/': x = y / x; break;
        default: abort();
        }
#endif
    }
    if (width == 32) {
        volatile float rounded = (float)x;
        x = rounded;
    }
    Slot result;
    rune_memcpy(&result, &x, 8);
    return result;
}

void rs_print(const Slot *slot, int kind, int separator, int unused) {
    (void)unused;
    rs_trace_value(kind, kind == -3 ? 0 : *slot, separator);
}

void rs_fail32(const Site *site, const char *message, int fatal, int unused) {
    (void)unused;
    fail(site, message);
    if (fatal) rs_uncaught(rs_pending);
}

_Noreturn void rs_exit(int status) { exit(status); }
