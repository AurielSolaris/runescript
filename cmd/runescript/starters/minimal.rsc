package main;
use "rune:dom";

public Element App() {
    Signal<int> count = signal(0);
    Computed<int> doubled = computed(() => count() * 2);
    template {
        <main css:scope=".active { background: var(--accent); }">
            <h1>RuneScript</h1>
            <p>Double {{ doubled() }}</p>
            <button type="button" id="increment" class:active={{ count() > 0 }}
                style:--accent={{ "#81ebbd" }} onclick={{ () => count.set(count() + 1) }}>
                Count {{ count() }}
            </button>
        </main>
    }
}

protected int main() {
    dom.renderApp(App, "#app");
    return 0;
}
