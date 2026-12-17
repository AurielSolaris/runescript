package main;
use "rune:dom";

public Element Dashboard() {
    Signal<int> done = signal(3);
    Signal<int> pending = signal(5);
    Computed<int> total = computed(() => done() + pending());
    private void complete() {
        dom.batch(() => {
            done.set(done() + 1);
            pending.set(pending() - 1);
        });
    }
    dom.effect(() => trace(done(), "completed"));
    template {
        <main>
            <h1>Project overview</h1>
            <p>{{ done() }} of {{ total() }} completed</p>
            <progress value={{ (float64) done() }} max="8"></progress>
            <button type="button" disabled={{ pending() == 0 }} onclick={{ complete }}>Complete task</button>
        </main>
    }
}

protected int main() {
    dom.renderApp(Dashboard, "#app");
    return 0;
}
