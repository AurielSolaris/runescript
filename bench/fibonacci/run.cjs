function fibonacci(n) {
    if (n < 2) return n;
    return fibonacci(n - 1) + fibonacci(n - 2);
}

function benchmark(budget, n) {
    let total = 0, result = 0;
    const samples = [];
    while (total < budget) {
        const start = performance.now();
        result = fibonacci(n);
        const ms = performance.now() - start;
        total += ms;
        samples.push(ms);
    }
    if (!samples.length) return [0, 0, 0, 0, 0, 0];
    const mean = total / samples.length;
    const variance = samples.reduce((sum, ms) => sum + (ms - mean) ** 2, 0) / samples.length;
    return [mean, Math.sqrt(variance), samples.reduce((a,b) => Math.min(a,b)),
        samples.reduce((a,b) => Math.max(a,b)), samples.length, result];
}

const [run, warmup, n] = process.argv.slice(2).map(Number);
benchmark(warmup, n);
console.log(benchmark(run, n).join(","));
