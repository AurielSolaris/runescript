package hoststdlib;

use "std:time";

protected int score(Array<uint8> data) {
    return data.length + (int) data[0];
}

protected void measure(int() run, Array<string> args) {
    int repeats = (int) args[2];
    int warmups = (int) args[3];
    int samples = (int) args[4];
    for (int sample = 0; sample < warmups + samples; sample++) {
        int checksum = 0;
        int64 start = time.nowNanoSec();
        for (int i = 0; i < repeats; i++) {
            checksum += run();
        }
        int64 elapsed = time.nowNanoSec() - start;
        if (sample >= warmups) {
            trace(elapsed, checksum);
        }
    }
}
