package bfs;

use "../../examples/bfs/solve.rsc";
use "std:process";
use "std:string";
use "std:time";

private string numbers(Array<int> values, int count) {
    Array<string> parts = [];
    for (int i = 0; i < count; i++) { parts.push((string) values[i]); }
    return "[" + string.join(parts, ",") + "]";
}

protected int main() {
    Maze maze = referenceMaze();
    Array<string> args = process.args();
    if (args.length == 1 && args[0] == "--maze") {
        trace(maze.start);
        trace(maze.goal);
        trace(numbers(maze.offsets, maze.offsets.length));
        trace(numbers(maze.neighbors, maze.neighbors.length));
        return 0;
    }
    if (args.length != 3) {
        trace("Expected repeats, warmups and samples");
        return 1;
    }

    int repeats = (int) args[0];
    int warmups = (int) args[1];
    int samples = (int) args[2];
    SearchTrace history = SearchTrace{order: [], parents: [], ends: []};
    Array<int> path = solve(maze.offsets, maze.neighbors, maze.start, maze.goal, true, history);
    trace(numbers(history.order, history.parents.length));
    trace(numbers(history.parents, history.parents.length));
    trace(numbers(history.ends, history.ends.length));
    trace(numbers(path, path.length));

    Array<string> timings = [];
    for (int batch = 0; batch < warmups + samples; batch++) {
        int total = 0;
        int64 begin = time.nowNanoSec();
        for (int i = 0; i < repeats; i++) {
            Array<int> route = solve(maze.offsets, maze.neighbors, maze.start, maze.goal, false, SearchTrace.null);
            total += route.length;
        }
        int64 elapsed = time.nowNanoSec() - begin;
        if (total != path.length * repeats) {
            trace("Wrong path length in timed batch");
            return 1;
        }
        if (batch >= warmups) { timings.push((string) elapsed); }
    }
    trace("[" + string.join(timings, ",") + "]");
    return 0;
}
