package test;

use "std:time";

protected int main() {
    float64 start = time.now();
    int64 ms = time.nowMilliSec();
    int64 ns = time.nowNanoSec();
    time.sleep(5);
    trace(start > 0.0, ms > 0, ns / 1000000 >= ms);
    trace(time.last(start) >= 0.004, time.nowNanoSec() - ns >= 4000000, time.nowMilliSec() - ms >= 4);
    time.sleep(0);
    time.sleep(-1);
    return 0;
}
