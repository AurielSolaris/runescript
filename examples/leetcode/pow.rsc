package main;

public float64 myPow(float64 x, int n) {
    int i = 0;
    float64 j = 1.0;
    while (i < n) {
        j = j * x;
        i++;
    }
    if (n < 0) {
        while (i < -n) {
            j = j / x;
            i++;
        }
    }
    return j;
}

protected int main() {
    trace(myPow(2.0, 10));
    trace(myPow(2.0, -2));
    trace(myPow(2.0, 0));
    trace(myPow(8.88023, 3));   // expect ~700.28148
    return 0;
}
