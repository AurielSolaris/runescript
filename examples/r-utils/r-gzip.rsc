package rgzip;

use "./cli.rsc";
use "./compression.rsc";

private int runCompression(Array<string> args) {
    return compression.run(args, "r-gzip", "gzip", ".gz");
}

protected int main() {
    return cli.run("r-gzip", "[-cdfktq] [FILE ...]", runCompression);
}
