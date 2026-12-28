package examples;

private uint64 wordSize(bool enabled) __C__x86_64 {
    _Static_assert(sizeof(void *) == 8, "expected the x86-64 body");
    if (!enabled) { return UINT64_MAX; }
    return 8 * sizeof(void *);
} __C__x86 {
    _Static_assert(sizeof(void *) == 4, "expected the x86 body");
    if (!enabled) { return UINT64_MAX; }
    return 8 * sizeof(void *);
};

protected int main() {
    uint64(bool) width = wordSize;
    trace(width(true), width(false));
    return 0;
}
