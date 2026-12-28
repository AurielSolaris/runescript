package examples;

private float32 narrow(float64 x, float32 y) __C__x86_64 {
    return (float)x / y;
} __C__x86 {
    return (float)x / y;
};

private float64 widen(float32 x, float64 y) __C__x86_64 {
    return (double)x + y;
} __C__x86 {
    return (double)x + y;
};

protected int main() {
    trace(narrow(5.0, 4.0), widen(1.25, 0.5));
    return 0;
}
