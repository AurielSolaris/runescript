package notebook;
use "rune:dom";
use "rune:router";
use "rune:window";
use "rune:document";
use "rune:storage";
use "rune:history";
use "rune:clipboard";

public Element Frame() {
    template {
        <main>
            <header>{{ dom.slot("header") }}</header>
            <section>{{ dom.children() }}</section>
        </main>
    }
}

public Element Title() {
    template { <h1>{{ dom.context("title", "Untitled") }}</h1> }
}

public Element Notes() {
    SignalArray<string> notes = dom.signalArray();
    SignalMap<string, int> counts = dom.signalMap();
    SignalSet<string> labels = dom.signalSet();
    Signal<int> width = signal(window.width());
    Signal<string> status = signal("");
    dom.onDestroy(window.onResize(() => width.set(window.width())));

    private void add() {
        notes.push("New note");
        labels.add("draft");
        counts.set("draft", notes.size());
        storage.set("last", "New note");
    }

    private void copy() {
        clipboard.writeText(storage.get("last", ""), (bool ok, string result) => {
            if (ok) { status.set("Copied"); }
            else { status.set(result); }
        });
    }

    template {
        <article>
            <button id="add" onclick={{ add }}>Add</button>
            <button id="copy" onclick={{ copy }}>Copy last note</button>
            <output>{{ status() }}</output>
            <p>Window width {{ width() }}</p>
            <p id="totals">{{ counts.get("draft", 0) }} drafts, {{ labels.size() }} labels</p>
            <ul>
                $foreach (string note in notes)
                    <li>{{ note }}</li>
                $endforeach
            </ul>
            <a href="#/about">About</a>
        </article>
    }
}

public Element Home() {
    document.setTitle("Notes");
    Signal<string> title = signal("Notebook");
    dom.provideSignal("title", title);
    template {
        <div>{{ dom.compose(Frame, () => {
            dom.named("header", Title);
            dom.child(Notes);
        }) }}</div>
    }
}

public Element About() {
    document.setTitle("About");
    template {
        <article>
            <h1>About this notebook</h1>
            <p>{{ storage.get("last", "No saved note") }}</p>
            <button onclick={{ () => history.back() }}>Back</button>
        </article>
    }
}

protected int main() {
    router.route("/", Home);
    router.route("/about", About);
    router.mount("#app", "hash");
    return 0;
}
