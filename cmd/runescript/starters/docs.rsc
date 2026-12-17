package main;
use "rune:dom";
use "rune:router";

public Element Index() {
    template {
        <main>
            <h1>Documentation</h1>
            <a href="#/guide/Introduction">Introduction</a>
            <a href="#/guide/Components">Components</a>
        </main>
    }
}

public Element Chapter() {
    template {
        <main>
            <h1>{{ router.param("chapter") }}</h1>
            <p>Edit main.rsc to add chapter content.</p>
            <a href="#/">All chapters</a>
        </main>
    }
}

protected int main() {
    router.route("/", Index);
    router.route("/guide/:chapter", Chapter);
    router.notFound(Index);
    router.mount("#app", "hash");
    return 0;
}
