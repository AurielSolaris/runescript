package rxz;

use "./cli.rsc";
use "./compression.rsc";

private int runCompression(Array<string> args) {
    return compression.run(args, "r-xz", "xz", ".xz");
}

protected int main() {
    return cli.run("r-xz", "[-cdfktq] [FILE ...]", runCompression);
}
