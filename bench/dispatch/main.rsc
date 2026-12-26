package dispatch;

use "std:process";
use "std:time";

public interface Step<int> {
    int next(int value);
}

public class Direct {
    public int next(int value) { return value + 2; }
}

public class Base {
    public int next(int value) { return value + 1; }
}

public class Variant extends Base implements Step<int> {
    public override int next(int value) { return value + 2; }
}

private int64 directBatch(Direct item, int count) {
    int64 sum = 0;
    for (int i = 0; i < count; i++) { sum += (int64) item.next(i); }
    return sum;
}

private int64 baseBatch(Base item, int count) {
    int64 sum = 0;
    for (int i = 0; i < count; i++) { sum += (int64) item.next(i); }
    return sum;
}

private int64 interfaceBatch(Step<int> item, int count) {
    int64 sum = 0;
    for (int i = 0; i < count; i++) { sum += (int64) item.next(i); }
    return sum;
}

protected int main() {
    Array<string> args = process.args();
    int count = (int) args[0];
    int warmups = (int) args[1];
    int samples = (int) args[2];

    Direct direct = new Direct();
    Variant variant = new Variant();
    // Verify the same work is performed in each batch and keep it observable.
    int64 expected = (int64) count * ((int64) count + 3) / 2;
    int64 total = 0;
    int64 start = 0;
    int64 elapsed = 0;
    for (int batch = 0; batch < warmups + samples; batch++) {
        // Rotate which case runs first.
        for (int offset = 0; offset < 3; offset++) {
            int mode = (batch + offset) % 3;
            start = time.nowNanoSec();
            if (mode == 0) { total = directBatch(direct, count); }
            else if (mode == 1) { total = baseBatch(variant, count); }
            else { total = interfaceBatch(variant, count); }
            elapsed = time.nowNanoSec() - start;
            if (total != expected) { return 1; }
            if (batch >= warmups) { trace(mode, elapsed, total); }
        }
    }
    return 0;
}
