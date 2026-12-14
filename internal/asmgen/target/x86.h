// i386 returns a Slot in EDX:EAX. Helpers receive a pointer to the live
// RuneScript stack, with the right operand first. No x87 excess precision.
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
            snprintf(exact, sizeof(exact), "%lld", value);
        else if (op == '*')
            exact_product(exact, a, b);
        else if (op == '/')
            strcpy(exact, "9223372036854775808");
        else if ((uint64_t)value == 0)
            strcpy(exact, "-18446744073709551616");
        else
            snprintf(exact, sizeof(exact), "%s%llu", a < 0 ? "-" : "",
                     a < 0 ? 0ULL - (unsigned long long)value : (unsigned long long)value);
    }
    char *report;
    int n = op ? asprintf(&report, site->format, a, b, exact) : asprintf(&report, site->format, b);
    if (n < 0) no_memory();
    rs_pending = error_from_report(site, report, n);
    free(report);
    return 0;
}

Slot rs_float(const Slot *stack, int op, int width, int unused) {
    (void)unused;
    double x, y;
    rune_memcpy(&x, stack, 8);
    if (op == 'i') x = (double)(int64_t)stack[0];
    else if (op) {
        rune_memcpy(&y, stack+1, 8);
        switch (op) {
        case '+': x = y + x; break;
        case '-': x = y - x; break;
        case '*': x = y * x; break;
        case '/': x = y / x; break;
        default: abort();
        }
    }
    if (width == 32) x = (float)x;
    Slot result;
    rune_memcpy(&result, &x, 8);
    return result;
}

void rs_print(const Slot *slot, int kind, int separator, int unused) {
    (void)unused;
    if (kind == -1) printf("%lld", (long long)*slot);
    else if (kind == -2) fputs(*slot == (Slot)INT64_MIN ? "null" : *slot ? "true" : "false", stdout);
    else if (kind != -3) {
        rs_trace_value(kind, *slot, separator);
        return;
    }
    fputc(separator, stdout);
}

void rs_fail32(const Site *site, const char *message, int fatal, int unused) {
    (void)unused;
    fail(site, message);
    if (fatal) rs_uncaught(rs_pending);
}

_Noreturn void rs_exit(int status) { exit(status); }
