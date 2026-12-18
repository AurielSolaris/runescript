package home;
use "rune:dom";

public Element page() {
    template {
        <section style="padding: 24px; background-color: #edf4ff; color: #183454; border-radius: 12px">
            <h1>Home</h1>
            <p>RuneScript rendered this page at build time.</p>
        </section>
    }
}

protected int main() {
    dom.renderApp(page, "#app");
    return 0;
}
