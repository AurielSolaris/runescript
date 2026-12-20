package tests.js;

public void addValue(Set<int> values, int value) {
    values.append(value);
}

protected int main() {
    Set<int> values = [4, 8];
    Set<int> alias = values;
    addValue(alias, 12);
    trace(values.contains(4), values.contains(12), values.contains(3));

    try { values.append(12); }
    catch (Error error) { trace(error.message); }

    try { Set<string> duplicates = ["word", "word"]; trace(duplicates.isNull); }
    catch (Error error) { trace(error.message); }

    float64 zero = 0.0;
    float64 nan = zero / zero;
    Set<float64> floats = [zero, nan];
    trace(floats.contains(-zero), floats.contains(nan));
    return 0;
}
