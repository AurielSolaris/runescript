package rbzip2;

use "./cli.rsc";
use "./compression.rsc";

private int runCompression(Array<string> args) {
    return compression.run(args, "r-bzip2", "bzip2", ".bz2");
}

protected int main() {
    return cli.run("r-bzip2", "[-cdfktq] [FILE ...]", runCompression);
}
