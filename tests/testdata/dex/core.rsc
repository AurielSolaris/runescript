package dexfixture;

use "./tests/testdata/dex/core.rsm";
use "std:string";

public struct Point {
    int x;
    int y;
}

public class Counter {
    public static int opened = 0;
    public int n;
    public Counter(int n) {
        Counter.opened += 1;
        this.n = n;
    }
    public int add(int delta) {
        this.n += delta;
        return this.n;
    }
}

public interface Named<int> {
    string name();
}

public class Actor extends Counter implements Named<int> {
    public Actor(int n) { super(n); }
    public override int add(int delta) { return super.add(delta * 2); }
    public string name() { return "actor"; }
}

public class Retry {
    public static int attempts = 0;
    public static int value = Retry.initialize();
    private static int initialize() {
        Retry.attempts += 1;
        if (Retry.attempts == 1) { throw new ArgumentError("retry", 8); }
        return 19;
    }
}

private int nullable(int n) { return n; }

private int numeric() {
    int huge = 100000;
    if (huge * huge / huge != huge) { return 101; }
    uint a = 1;
    uint b = 9;
    if (a - b + b != a) { return 102; }
    uint64 max = 18446744073709551615;
    if (max / (uint64)3 != (uint64)6148914691236517205) { return 103; }
    int64 minimum = -9223372036854775808;
    try {
        return (int)(minimum / (int64)-1);
    } catch (RangeError e) {
        if (e.errorID != 2) { return 104; }
    }
    int8 narrow = 127;
    try {
        narrow += 1;
        return 152;
    } catch (RangeError e) {
        if (e.errorID != 2 || narrow != (int8)127) { return 153; }
    }
    uint8 mask = 15;
    if (~mask != (uint8)240 || (mask << 1) != (uint8)30) { return 105; }
    float32 f = 16777216;
    if (f + (float32)1 != f) { return 106; }
    float64 zero = 0;
    float64 nan = zero / zero;
    if (!isNaN(nan) || nan == nan || nan < zero || isFinite((float64)1 / zero)) { return 107; }
    if ((int)(float64)-3.9 != -3 || (int)"-456" != -456) { return 108; }
    if ((float64)"1.25e+2" != (float64)125 || !isNaN((float64)"NaN")) { return 109; }
    return 0;
}

private int collections() {
    Array<int> values = [1, int.null, 3];
    Array<int> alias = values;
    values.push(4);
    alias[0] += 2;
    values.insert(2, 7);
    if (alias.length != 5 || alias[0] != 3 || !alias[1].isNull) { return 111; }
    Array<int> copy = values.slice(1, 4);
    if (copy.length != 3 || copy.indexOf(7) != 1 || values.pop() != 4) { return 112; }
    copy.reverse();
    if (copy[0] != 3 || values[2] != 7) { return 113; }
    Array<int> sorted = [3, 1, 4, 1, 2];
    sorted.sort();
    if (sorted[0] != 1 || sorted[4] != 4) { return 119; }
    sorted.sort((int x, int y) => x > y);
    if (sorted[0] != 4 || sorted[4] != 1) { return 120; }
    try {
        sorted.sort((int x, int y) => {
            if (x != y) { throw new Error("stop sorting"); }
            return false;
        });
        return 150;
    } catch (Error e) {
        if (e.message != "stop sorting" || sorted[0] != 4) { return 151; }
    }
    try {
        trace(values[-1]);
        return 114;
    } catch (RangeError e) {
        if (e.errorID != 11) { return 115; }
    }
    Set<int> s = [1, 3];
    if (!s.contains(1) || s.contains(2)) { return 116; }
    try {
        s.append(1);
        return 117;
    } catch (Error e) {
        if (e.errorID != 14) { return 118; }
    }
    return 0;
}

private int owners() {
    Point p = Point{x: 5, y: 7};
    Point q = p;
    q.x = 8;
    if (q == p || p.x != 5 || q.y != 7) { return 121; }
    Counter first = new Counter(16);
    Counter second = first;
    int(int) bound = first.add;
    if (first != second || Counter.opened != 1 || bound(4) != 20 || second.n != 20) { return 122; }
    int(int) invoke = crossModule;
    if (invoke(second.n) != 21) { return 123; }
    Counter base = new Actor(21);
    Named<int> named = new Actor(0);
    if (base.add(2) != 25 || named.name() != "actor" || Counter.opened != 3) { return 124; }
    trace(base, p);
    try {
        return Retry.value;
    } catch (ArgumentError e) {
        if (e.errorID != 8 || Retry.value != 19 || Retry.attempts != 2) { return 125; }
    }
    return 0;
}

private int controls() {
    if (!nullable(int.null).isNull || nullable(0).isNull) { return 131; }
    int sum = 0;
    for (int i = 0; i < 10; i++) {
        try {
            if (i == 2) { continue; }
            if (i == 4) { break; }
            sum += i;
        } finally {
            sum += 10;
        }
    }
    if (sum != 54) { return 132; }
    try {
        try {
            int x;
            sum = x + 1;
            return 133;
        } catch (RangeError e) {
            return e.errorID;
        } finally {
            sum += 100;
        }
    } catch (TypeError e) {
        if (e.name != "TypeError" || e.errorID != 13 || sum != 154) { return 134; }
    }
    try {
        try { throw new ArgumentError("replace", 3); }
        finally { return 0; }
    } catch (Error e) { return e.errorID; }
}

private int text() {
    string s = "aé🙂";
    if (string.len(s) != 7 || string.runeCount(s) != 3 || string.index(s, "🙂") != 3) { return 141; }
    if (string.slice(s, 1, 3) != "é" || string.compare("𐀀", "") <= 0) { return 142; }
    if ((char)"🙂" != '🙂' || (string)'🙂' != "🙂") { return 143; }
    if (string.trimSpace("\u{0085}\u{00a0}a  b\u{3000}") != "a  b") { return 145; }
    if (string.trimSpace("\u{2003}\u{202f}") != "" || string.trimSpace("\u{001c}x") != "\u{001c}x") { return 146; }
    if (string.len("a\u{0}b") != 3 || string.index("a\u{0}b", "b") != 2) { return 144; }
    trace(s, nullable(int.null), 42);
    trace((float64)"1e21", (float64)"1e-6", (float64)"1e-7", (float32)"1.2", (float64)"5e-324");
    return 0;
}

protected int main() {
    int result = numeric();
    if (result != 0) { return result; }
    result = collections();
    if (result != 0) { return result; }
    result = owners();
    if (result != 0) { return result; }
    result = controls();
    if (result != 0) { return result; }
    result = text();
    if (result != 0) { return result; }
    return 42;
}
