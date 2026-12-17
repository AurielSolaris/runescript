package main;
use "rune:dom";
use "rune:events";

public Element Desktop() {
    Signal<bool> open = signal(true);
    Signal<float64> x = signal(0.0);
    Signal<float64> start = signal(0.0);
    private void grab(PointerEvent event) {
        start.set(event.clientX - x());
        event.currentTarget.setPointerCapture(event.pointerId);
    }
    private void drag(PointerEvent event) {
        if (event.buttons != 0) {
            x.set(event.clientX - start());
        }
    }
    template {
        <main css:scope="section { padding: 1rem; background: #253252; border-radius: 8px; } header { cursor: grab; touch-action: none; }">
            <h1>Desktop</h1>
            $if (open())
                <section style:transform={{ "translateX(" + (string) x() + "px)" }}>
                    <header onpointerdown={{ grab }} onpointermove={{ drag }}>Drag horizontally</header>
                    <p>Welcome to RuneScript.</p>
                    <button type="button" onclick={{ () => open.set(false) }}>Close</button>
                </section>
            $else
                <button type="button" onclick={{ () => open.set(true) }}>Open window</button>
            $endif
        </main>
    }
}

protected int main() {
    dom.renderApp(Desktop, "#app");
    return 0;
}
