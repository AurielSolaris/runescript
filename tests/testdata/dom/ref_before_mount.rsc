package main;
use "rune:dom";
public Element App() {
    ElementRef field = dom.ref();
    field.get().focus();
    template { <input ref={{ field }}> }
}
protected int main() {
    dom.renderApp(App, "#app");
    return 0;
}
