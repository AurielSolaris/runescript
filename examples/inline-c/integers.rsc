package examples;

private int64 total(int8 a, int16 b, int32 c, int64 d, uint8 e, uint16 f, uint32 g) __C__x86_64 {
    return (int64_t)a + b + c + d + e + f + g;
} __C__x86 {
    return (int64_t)a + b + c + d + e + f + g;
};

protected int main() {
    trace(total(-7, -20, 3, -4294967296, 10, 1000, 2000));
    return 0;
}
