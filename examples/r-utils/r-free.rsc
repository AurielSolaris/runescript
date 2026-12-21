package rfree;

use "./cli.rsc";
use "std:fs";
use "std:string";

private int64 memory(Array<string> values, string key) {
    for (int i = 0; i < values.length; i++) {
        if (string.hasPrefix(values[i], key + ":")) {
            Array<string> fields = string.fields(values[i]);
            return (int64) fields[1];
        }
    }
    return 0;
}

private string display(int64 kib, cli.Options options) {
    if (options.has("h")) { return cli.human(kib * 1024); }
    if (options.has("b")) { return (string) (kib * 1024); }
    if (options.has("m")) { return (string) (kib / 1024); }
    if (options.has("g")) { return (string) (kib / 1048576); }
    return (string) kib;
}

private int free(Array<string> args) {
    cli.Options options = cli.options(args, "bkmgh");
    cli.count(options.operands, 0, 0);
    Array<string> values = string.split(fs.readFile("/proc/meminfo"), "\n");
    int64 total = memory(values, "MemTotal");
    int64 available = memory(values, "MemAvailable");
    int64 unused = memory(values, "MemFree");
    int64 shared = memory(values, "Shmem");
    int64 cache = memory(values, "Buffers") + memory(values, "Cached") + memory(values, "SReclaimable");
    int64 swap = memory(values, "SwapTotal");
    int64 swapFree = memory(values, "SwapFree");
    trace("\ttotal\tused\tfree\tshared\tbuff/cache\tavailable");
    trace("Mem:\t" + display(total, options) + "\t" + display(total - available, options) + "\t"
        + display(unused, options) + "\t" + display(shared, options) + "\t" + display(cache, options)
        + "\t" + display(available, options));
    trace("Swap:\t" + display(swap, options) + "\t" + display(swap - swapFree, options)
        + "\t" + display(swapFree, options));
    return 0;
}

protected int main() {
    return cli.run("r-free", "[-bkmgh]", free);
}
