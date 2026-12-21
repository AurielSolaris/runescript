package rrg;

use "./cli.rsc";
use "./search.rsc";

private int rg(Array<string> args) {
    return search.run(args, "r-rg", true);
}

protected int main() {
    return cli.run("r-rg", "[-FinvclqsHh] [--hidden] [-e PATTERN ...] [PATTERN] [PATH ...]", rg);
}
