package bench;

use "std:math";
use "std:process";
use "std:time";

public int64 fibonacci(int n) {
    if (n < 2) {
        return (int64) n;
    }
    return fibonacci(n - 1) + fibonacci(n - 2);
}

private void benchmark(int n, int budgetMs, bool report) {
    int64 budget = (int64) budgetMs * 1000000;
    int64 total = 0;
    int64 result = 0;
    int count = 0;
    float64 mean = 0.0;
    float64 squares = 0.0;
    float64 low = 0.0;
    float64 high = 0.0;
    while (total < budget) {
        int64 start = time.nowNanoSec();
        result = fibonacci(n);
        int64 elapsed = time.nowNanoSec() - start;
        total += elapsed;
        count++;
        // Welford's algorithm keeps statistics outside the timed interval.
        float64 ms = (float64) elapsed / 1000000.0;
        float64 delta = ms - mean;
        mean += delta / (float64) count;
        squares += delta * (ms - mean);
        if (count == 1 || ms < low) { low = ms; }
        if (ms > high) { high = ms; }
    }
    if (report) {
        float64 deviation = 0.0;
        if (count > 0) { deviation = math.sqrt(squares / (float64) count); }
        trace((string) mean + "," + (string) deviation + "," + (string) low + "," +
              (string) high + "," + (string) count + "," + (string) result);
    }
}

protected int main() {
    Array<string> args = process.args();
    if (args.length != 3) { return 1; }
    int runMs = (int) args[0];
    int warmupMs = (int) args[1];
    int n = (int) args[2];
    if (runMs < 0 || warmupMs < 0 || n > 47) { return 1; }
    benchmark(n, warmupMs, false);
    benchmark(n, runMs, true);
    return 0;
}
