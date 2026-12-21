package sample;

public class Counter {
    public static int count = 2;
    private int amount;
    public Counter(int amount) { this.amount = amount; Counter.count += 1; }
    public static int current() { return Counter.count; }
    public int get value() { return this.amount; }
    public void set value(int n) { this.amount = n; }
    public int add(int n) { return this.value + n; }
}
public class Better extends Counter {
    public Better(int n) { super(n); }
    public override int add(int n) { return super.add(n) * 2; }
}
public class Shared {
    public static int missing;
    public static int recursive = Shared.recursive + 1;
    private static int saved = 4;
    public static int get value() { return Shared.saved; }
    public static void set value(int n) { Shared.saved = n; }
}
protected int main() {
    Counter a = new Better(3);
    int(int) add = a.add;
    a.value += 2;
    trace(a.value, add(3), Counter.current());
    Shared.value += 3;
    trace(Shared.value, Shared.missing.isNull);
    try { trace(Shared.recursive); } catch (Error e) { trace(e.message); }
    Shared.missing = 9;
    trace(Shared.missing);
    return 0;
}
