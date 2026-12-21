package sample;
use "rune:dom";
public struct Item { int id; string label; }
public Array<Item> rows(int stage, Array<Item> items) {
    if (stage == 1) { return [items[1], items[0]]; }
    if (stage == 2) { return [items[1], Item{id: 1, label: "edited"}, Item{id: 3, label: "three"}]; }
    if (stage == 3) { return [items[1], items[1]]; }
    return items;
}
public Element Row(string label) {
    trace("build", label);
    template { <li>{{ label }}</li> }
}
public Element ForwardRow(string label) {
    template { <Row label={{ label }}/> }
}
public Element App() {
    Signal<int> stage = signal(0);
    Array<Item> items = [Item{id: 1, label: "one"}, Item{id: 2, label: "two"}];
    template {
        <main>
            <button id="swap" onclick={{ () => stage.set(1) }}>Swap</button>
            <button id="edit" onclick={{ () => stage.set(2) }}>Edit</button>
            <button id="duplicate" onclick={{ () => stage.set(3) }}>Duplicate</button>
            <ul>$foreach (Item item in rows(stage(), items); key item.id)<ForwardRow label={{ item.label }}/>$endforeach</ul>
        </main>
    }
}
protected int main() { dom.renderApp(App, "#app"); return 0; }
// click: #swap
// click: #edit
// click: #duplicate
