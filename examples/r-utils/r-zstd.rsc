package rzstd;

use "./cli.rsc";
use "./compression.rsc";

private int runCompression(Array<string> args) {
    return compression.run(args, "r-zstd", "zstd", ".zst");
}

protected int main() {
    return cli.run("r-zstd", "[-cdfktq] [FILE ...]", runCompression);
}
