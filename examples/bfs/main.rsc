package bfs;

use "./solve.rsc";
use "rune:dom";
use "rune:events";
use "rune:scheduler";

private string playLabel(bool playing, int frame, int total) {
    if (playing) { return "Pause"; }
    if (frame == total) { return "Replay"; }
    if (frame == 0) { return "Play search"; }
    return "Resume";
}

private string cellState(int cell, int frame, SearchTrace history, Array<int> path) {
    if (frame == history.parents.length && path.contains(cell)) { return "route"; }
    int position = history.order.indexOf(cell);
    if (position < 0 || position >= history.ends[frame]) { return "unseen"; }
    if (position == frame - 1) { return "active"; }
    if (position < frame) { return "checked"; }
    return "queued";
}

private string describeCell(int cell, Maze maze, int frame, SearchTrace history, Array<int> path) {
    string label = $"Cell ${cell}";
    if (cell == maze.start) { label += " · start"; }
    if (cell == maze.goal) { label += " · exit"; }
    return label + " · " + cellState(cell, frame, history, path);
}

private string searchStatus(int frame, SearchTrace history, Array<int> path) {
    if (frame == 0) { return "Ready to search"; }
    if (frame == history.parents.length) {
        if (path.length == 0) { return "No route found"; }
        return "Shortest path found";
    }
    return $"Checked cell ${history.order[frame - 1]}";
}

private string parentLabel(int frame, SearchTrace history) {
    if (frame == 0) { return "The start cell is first in the queue."; }
    if (frame == 1) { return "The start cell has no predecessor."; }
    return $"Reached from cell ${history.parents[frame - 1]}.";
}

public Element Visualizer() {
    Maze maze = referenceMaze();
    SearchTrace history = SearchTrace{order: [], parents: [], ends: []};
    Array<int> path = solve(maze.offsets, maze.neighbors, maze.start, maze.goal, true, history);
    Array<int> cells = [];
    for (int cell = 0; cell < maze.offsets.length - 1; cell++) {
        cells.push(cell);
    }

    Signal<int> frame = signal(0);
    Signal<int> total = signal(history.parents.length);
    Signal<bool> playing = signal(false);
    Signal<int> speed = signal(1);

    private void advance() {
        frame.set(frame() + 1);
        if (frame() == total()) { playing.set(false); }
    }

    private void togglePlay() {
        if (playing()) {
            playing.set(false);
        } else {
            if (frame() == total()) { frame.set(0); }
            playing.set(true);
        }
    }

    private void seek(InputEvent event) {
        playing.set(false);
        frame.set((int) event.value);
    }

    dom.effect(() => {
        if (playing()) {
            void() cancel = scheduler.interval(230 / speed(), advance);
            dom.onCleanup(cancel);
        }
    });

    template {
        <main class="page">
            <header class="page-header">
                <p class="eyebrow">Algorithm visualizer</p>
                <h1>Breadth-first search<span>.</span></h1>
                <p>Follow the queue through an 11 × 9 maze to find the shortest path.</p>
            </header>

            <div class="workspace">
                <section class="maze-panel" aria-label="Maze and playback">
                    <div class="board">
                        <div class="board-heading">
                            <h2>Maze</h2>
                            <span>11 columns × 9 rows</span>
                        </div>
                        <div class="maze" role="img" aria-label={{ searchStatus(frame(), history, path) }}>
                            $foreach (int cell in cells)
                                <div class="cell" data-cell={{ (string) cell }}
                                    data-state={{ cellState(cell, frame(), history, path) }}
                                    data-right={{ (string) hasPassage(maze, cell, cell + 1) }}
                                    data-down={{ (string) hasPassage(maze, cell, cell + maze.columns) }}
                                    title={{ describeCell(cell, maze, frame(), history, path) }}>
                                    $if (cell == maze.start)
                                        <span class="endpoint start">S</span>
                                    $elseif (cell == maze.goal)
                                        <span class="endpoint exit">E</span>
                                    $else
                                        <span class="cell-dot"></span>
                                    $endif
                                </div>
                            $endforeach
                        </div>
                        <ul class="legend" aria-label="Maze legend">
                            <li><i class="key start-key">S</i> Start</li>
                            <li><i class="key exit-key">E</i> Exit</li>
                            <li><i class="key active-key"></i> Current</li>
                            <li><i class="key queued-key"></i> Queued</li>
                            <li><i class="key checked-key"></i> Checked</li>
                            <li><i class="key route-key"></i> Shortest path</li>
                        </ul>
                    </div>
                    <div class="playback">
                        <div class="controls">
                            <button id="play" class="primary" type="button" onclick={{ togglePlay }}>
                                {{ playLabel(playing(), frame(), total()) }}
                            </button>
                            <button id="previous" class="control" type="button" aria-label="Previous step" title="Previous step"
                                disabled={{ frame() == 0 }} onclick={{ () => { playing.set(false); frame.set(frame() - 1); } }}>
                                <span aria-hidden="true">←</span>
                            </button>
                            <button id="next" class="control" type="button" aria-label="Next step" title="Next step"
                                disabled={{ frame() == total() }} onclick={{ () => { playing.set(false); advance(); } }}>
                                <span aria-hidden="true">→</span>
                            </button>
                            <button id="reset" class="control reset" type="button"
                                onclick={{ () => { playing.set(false); frame.set(0); } }}>Reset</button>
                            <label class="speed">Speed
                                <select id="speed" onchange={{ (InputEvent event) => speed.set((int) event.value) }}>
                                    <option value="1">1×</option>
                                    <option value="2">2×</option>
                                    <option value="4">4×</option>
                                </select>
                            </label>
                        </div>
                        <div class="timeline">
                            <input id="timeline" type="range" min="0" max={{ (string) total() }}
                                value={{ (string) frame() }} aria-label="Search step" oninput={{ seek }}>
                            <span class="step-count">{{ frame() }} / {{ total() }}</span>
                        </div>
                    </div>
                </section>

                <aside class="inspector" aria-label="Search details">
                    <section class="search-card" aria-labelledby="search-heading">
                        <h2 id="search-heading">Search progress</h2>
                        <p id="search-status" class="search-status">{{ searchStatus(frame(), history, path) }}</p>
                        <p id="parent" class="parent">{{ parentLabel(frame(), history) }}</p>
                        <dl class="stats">
                            <div><dt>Cells checked</dt><dd id="checked-count">{{ frame() }}</dd></div>
                            <div><dt>Path moves</dt><dd id="path-moves">
                                $if (frame() == total() && path.length > 0)
                                    {{ path.length - 1 }}
                                $else
                                    —
                                $endif
                            </dd></div>
                        </dl>
                    </section>
                    <section class="queue-card" aria-labelledby="queue-heading">
                        <h2 id="queue-heading">Queue <span id="queue-count">{{ history.ends[frame()] - frame() }}</span></h2>
                        $if (frame() == total())
                            <p>Cells left in the queue when the search stopped.</p>
                        $else
                            <p>The next cell to check is at the front.</p>
                        $endif
                        <ol id="queue" aria-label="Queued cells, front to back">
                            $foreach (int queued in history.order.slice(frame(), history.ends[frame()]))
                                <li>{{ queued }}</li>
                            $endforeach
                        </ol>
                        $if (history.ends[frame()] == frame())
                            <p class="empty-queue">The queue is empty.</p>
                        $endif
                    </section>
                    <section class="how-it-works">
                        <h2>How it works</h2>
                        <p>Take a cell from the front of the queue and add its unvisited neighbors to the back. When the exit is reached, follow each cell’s predecessor back to the start.</p>
                    </section>
                </aside>
            </div>
        </main>
    }
}

protected int main() {
    dom.renderApp(Visualizer, "#app");
    return 0;
}
