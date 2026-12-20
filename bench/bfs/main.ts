declare var process: any;
declare function require(name: string): any;

interface SearchTrace {
    order: number[];
    parents: number[];
    ends: number[];
}

function solve(offsets: number[], neighbors: number[], start: number, goal: number, history: SearchTrace): number[] {
    var parents: number[] = [];
    for (var i = 0; i < offsets.length - 1; i++) {
        parents.push(-1);
    }
    var queue: number[] = [];
    if (history) {
        queue = history.order;
        history.ends.push(1);
    }
    queue.push(start);
    parents[start] = start;

    for (var head = 0; head < queue.length; head++) {
        var cell = queue[head];
        if (history) {
            history.parents.push(parents[cell]);
        }

        if (cell === goal) {
            if (history) {
                history.ends.push(queue.length);
            }
            var path: number[] = [goal];
            var at = goal;
            while (at !== start) {
                at = parents[at];
                path.push(at);
            }
            for (var left = 0; left < Math.floor(path.length / 2); left++) {
                var right = path.length - 1 - left;
                var swap = path[left];
                path[left] = path[right];
                path[right] = swap;
            }
            return path;
        }

        var end = offsets[cell + 1];
        for (var edge = offsets[cell]; edge < end; edge++) {
            var neighbor = neighbors[edge];
            if (parents[neighbor] === -1) {
                parents[neighbor] = cell;
                queue.push(neighbor);
            }
        }
        if (history) {
            history.ends.push(queue.length);
        }
    }
    return [];
}

var repeats = Number(process.argv[2]);
var warmups = Number(process.argv[3]);
var samples = Number(process.argv[4]);
var input: string[] = require("fs").readFileSync(0, "utf8").trim().split(/\r?\n/);
var start: number = JSON.parse(input[0]);
var goal: number = JSON.parse(input[1]);
var offsets: number[] = JSON.parse(input[2]);
var neighbors: number[] = JSON.parse(input[3]);

var recorded: SearchTrace = { order: [], parents: [], ends: [] };
var path = solve(offsets, neighbors, start, goal, recorded);
var output: number[][] = [recorded.order.slice(0, recorded.parents.length),
    recorded.parents, recorded.ends, path];
for (var index = 0; index < output.length; index++) {
    process.stdout.write(JSON.stringify(output[index]) + "\n");
}

var timings: number[] = [];
for (var batch = 0; batch < warmups + samples; batch++) {
    var total = 0;
    var begin = process.hrtime();
    for (var run = 0; run < repeats; run++) {
        total += solve(offsets, neighbors, start, goal, null).length;
    }
    var elapsed: number[] = process.hrtime(begin);
    if (total !== path.length * repeats) {
        throw new Error("Wrong path length in timed batch");
    }
    if (batch >= warmups) {
        timings.push(elapsed[0] * 1000000000 + elapsed[1]);
    }
}
process.stdout.write(JSON.stringify(timings) + "\n");
