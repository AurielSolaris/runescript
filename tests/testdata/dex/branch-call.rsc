package main;

private int select(int value) {
    if (value == 0) {
        return 7;
    } else {
        return 42;
    }
}

protected int main() {
    if (select(0) != 7) {
        return 1;
    }
    return select(1);
}
