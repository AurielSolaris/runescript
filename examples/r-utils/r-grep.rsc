package rgrep;

use "./cli.rsc";
use "./search.rsc";

private int grep(Array<string> args) {
    return search.run(args, "r-grep", false);
}

protected int main() {
    return cli.run("r-grep", "[-EFinvclqrsHh] [-e PATTERN ...] [PATTERN] [FILE ...]", grep);
}
