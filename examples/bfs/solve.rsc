package bfs;

use "std:string";

protected struct Maze {
    int columns;
    int start;
    int goal;
    Array<int> offsets;
    Array<int> neighbors;
}

protected Maze referenceMaze() {
    // Each cell is encoded as its degree followed by neighbors in the original order.
    Array<string> input = string.fields(
        "2 11 1  1 0  2 3 13  2 14 2  1 15  1 6  2 5 7  2 6 18  1 9  2 10 8  2 21 9" + " " +
        "2 12 0  3 13 23 11  2 2 12  3 25 3 15  2 14 4  2 17 27  2 18 16  3 7 17 19  2 18 20  2 19 31  2 32 10" + " " +
        "1 33  2 12 24  1 23  2 26 14  2 37 25  2 16 38  2 29 39  2 30 28  2 31 29  2 20 30  2 43 21" + " " +
        "3 44 34 22  2 33 35  2 34 36  1 35  2 38 26  2 27 37  2 28 40  2 39 41  3 40 42 52  2 41 53  2 54 32" + " " +
        "2 45 33  3 56 44 46  3 47 57 45  2 48 46  3 59 49 47  2 48 50  1 49  1 62  2 41 63  2 42 64  2 65 43" + " " +
        "2 66 56  2 55 45  2 46 68  1 69  2 60 48  2 61 59  3 72 62 60  2 61 51  2 52 74  3 53 65 75  2 64 54" + " " +
        "3 67 77 55  2 68 66  2 57 67  3 70 80 58  3 81 69 71  2 70 82  2 73 61  3 74 72 84  2 63 73  2 64 76  2 75 87" + " " +
        "2 66 88  1 89  2 80 90  2 69 79  2 82 70  3 83 81 71  2 94 82  2 73 95  2 96 86  1 85  2 76 98" + " " +
        "2 77 89  2 88 78  2 79 91  2 90 92  2 91 93  1 92  2 95 83  3 84 96 94  2 95 85  1 98  2 87 97");
    Array<int> offsets = [0];
    Array<int> neighbors = [];
    int at = 0;
    while (at < input.length) {
        int degree = (int) input[at];
        at++;
        for (int i = 0; i < degree; i++) {
            neighbors.push((int) input[at]);
            at++;
        }
        offsets.push(neighbors.length);
    }
    return Maze{columns: 11, start: 5, goal: 93, offsets: offsets, neighbors: neighbors};
}

protected bool hasPassage(Maze maze, int from, int to) {
    int end = maze.offsets[from + 1];
    for (int edge = maze.offsets[from]; edge < end; edge++) {
        if (maze.neighbors[edge] == to) { return true; }
    }
    return false;
}

protected struct SearchTrace {
    Array<int> order;
    Array<int> parents;
    Array<int> ends;
}

protected Array<int> solve(Array<int> offsets, Array<int> neighbors, int start, int goal, bool record, SearchTrace history) {
    Array<int> parent = [];
    for (int i = 0; i < offsets.length - 1; i++) {
        parent.push(-1);
    }

    Array<int> queue = [];
    if (record) {
        queue = history.order;
        history.ends.push(1);
    }
    queue.push(start);
    parent[start] = start;

    // Advancing the head avoids shifting the queue on each check.
    for (int head = 0; head < queue.length; head++) {
        int cell = queue[head];
        if (record) { history.parents.push(parent[cell]); }

        if (cell == goal) {
            if (record) { history.ends.push(queue.length); }
            Array<int> path = [goal];
            int at = goal;
            while (at != start) {
                at = parent[at];
                path.push(at);
            }
            for (int left = 0; left < path.length / 2; left++) {
                int right = path.length - 1 - left;
                int swap = path[left];
                path[left] = path[right];
                path[right] = swap;
            }
            return path;
        }

        int end = offsets[cell + 1];
        for (int edge = offsets[cell]; edge < end; edge++) {
            int neighbor = neighbors[edge];
            if (parent[neighbor] == -1) {
                parent[neighbor] = cell;
                queue.push(neighbor);
            }
        }
        if (record) { history.ends.push(queue.length); }
    }
    return [];
}
