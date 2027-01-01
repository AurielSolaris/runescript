package main;

// Deterministic decimal samples generated with seed 230037.
private void sample(string decimal) {
    trace((float64)decimal, (float32)decimal);
}

protected int main() {
    sample("-0");
    sample("NaN");
    sample("-Infinity");
    sample("+Infinity");
    sample("1e999");
    sample("16777217");
    sample("3.4028235677973366e38");
    sample("1.401298464324817e-45");
    sample("4.9406564584124654e-324");
    sample("1.7976931348623157e308");
    sample("2788061310964722e-9");
    sample("-2650623193079998e243");
    sample("2248033334288044e-233");
    sample("-8587167085777056e-278");
    sample("3305331844256902e-199");
    sample("-9033978543629531e225");
    sample("-664526920957901e-279");
    sample("-2061552687154375e-266");
    sample("5873472493911115e-130");
    sample("-5272842145903943e-252");
    sample("-1485844196303058e129");
    sample("9561646872492266e-273");
    sample("9123648331442608e-229");
    sample("6536339060644604e32");
    sample("-2471329306643253e-116");
    sample("-4348424503433805e279");
    sample("-374620124687801e298");
    sample("1230834295793925e255");
    sample("-2275971776950546e-210");
    sample("6519306704515024e-32");
    sample("-4792814283636704e-68");
    sample("-2524637637095617e-6");
    sample("1800780688707455e-212");
    sample("3390860069894065e257");
    return 42;
}
