import json
import sys
from time import perf_counter_ns


def solve(offsets, neighbors, start, goal, history=None):
    parents = []
    for _ in range(len(offsets) - 1):
        parents.append(-1)
    queue = []
    if history is not None:
        queue, predecessors, ends = history
        ends.append(1)
    queue.append(start)
    parents[start] = start

    head = 0
    while head < len(queue):
        cell = queue[head]
        head += 1
        if history is not None:
            predecessors.append(parents[cell])

        if cell == goal:
            if history is not None:
                ends.append(len(queue))
            path = [goal]
            at = goal
            while at != start:
                at = parents[at]
                path.append(at)
            for left in range(len(path) // 2):
                right = len(path) - 1 - left
                path[left], path[right] = path[right], path[left]
            return path

        for edge in range(offsets[cell], offsets[cell + 1]):
            neighbor = neighbors[edge]
            if parents[neighbor] == -1:
                parents[neighbor] = cell
                queue.append(neighbor)
        if history is not None:
            ends.append(len(queue))
    return []


def main():
    repeats, warmups, samples = map(int, sys.argv[1:])
    start, goal, offsets, neighbors = map(json.loads, sys.stdin.read().splitlines())
    history = ([], [], [])
    path = solve(offsets, neighbors, start, goal, history)
    order, parents, ends = history
    for values in (order[:len(parents)], parents, ends, path):
        print(json.dumps(values))

    timings = []
    for batch in range(warmups + samples):
        total = 0
        begin = perf_counter_ns()
        for _ in range(repeats):
            total += len(solve(offsets, neighbors, start, goal))
        elapsed = perf_counter_ns() - begin
        if total != len(path) * repeats:
            raise RuntimeError("Wrong path length in timed batch")
        if batch >= warmups:
            timings.append(elapsed)
    print(json.dumps(timings))


if __name__ == "__main__":
    main()
