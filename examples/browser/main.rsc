package main;

use "rune:dom";
use "rune:events";
use "rune:router";

public Element Terminal() {
    ElementRef prompt = dom.ref();
    Signal<string> command = signal("");
    Signal<string> previous = signal("");
    Signal<string> draft = signal("");
    Signal<string> output = signal("");

    private void submit(SubmitEvent event) {
        event.preventDefault();
        if (command() == "help") {
            router.navigate("/docs/terminal?from=prompt");
            return;
        }
        previous.set(command());
        output.set("> " + command());
        command.set("");
        draft.set("");
    }

    private void key(KeyboardEvent event) {
        if (event.key == "ArrowUp" && previous() != "") {
            event.preventDefault();
            if (command() != previous()) {
                draft.set(command());
            }
            command.set(previous());
        } else if (event.key == "ArrowDown") {
            event.preventDefault();
            command.set(draft());
        } else if (event.ctrlKey && event.key == "l") {
            event.preventDefault();
            output.set("");
        }
    }

    dom.onMount(() => prompt.get().focus());
    dom.onDestroy(() => trace("Terminal closed"));
    template {
        <main>
            <output>{{ output() }}</output>
            <form onsubmit={{ submit }}>
                <label for="command">Type help and press Enter</label>
                <input id="command" ref={{ prompt }} bind:value={{ command }} onkeydown={{ key }}>
                <button type="submit">Run</button>
            </form>
        </main>
    }
}

public Element Chapter() {
    template {
        <main>
            <h1>{{ router.param("chapter") }}</h1>
            <p>{{ router.query("from") }}</p>
            <button type="button" onclick={{ () => router.replace("/") }}>Return</button>
        </main>
    }
}

public Element Missing() {
    template { <p>Page not found</p> }
}

protected int main() {
    router.route("/", Terminal);
    router.route("/docs/:chapter", Chapter);
    router.notFound(Missing);
    router.mount("#app", "hash");
    return 0;
}
