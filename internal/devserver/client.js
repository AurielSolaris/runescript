// The runescript dev client: `runescript dev` injects it into the page. It
// applies code and stylesheet changes, shows compile errors in
// an overlay instead, and logs warnings to the console.
(() => {
  "use strict";
  let server = null, version = -1, box = null;

  function hide() {
    if (box) box.remove();
    box = null;
  }

  // showError shows text (diagnostics, as plain text) in an overlay.
  function showError(title, text) {
    hide();
    box = document.createElement("div");
    box.setAttribute("role", "alertdialog");
    box.setAttribute("aria-modal", "true");
    box.setAttribute("aria-label", title);
    box.style.cssText = "position:fixed;inset:0;z-index:2147483647;overflow:auto;padding:24px;" +
      "background:rgba(20,22,26,.94);color:#f0f3f6;font:14px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace";
    const head = document.createElement("div");
    head.style.cssText = "display:flex;justify-content:space-between;align-items:center;gap:16px;margin-bottom:12px";
    const h = document.createElement("strong");
    h.textContent = "runescript dev: " + title;
    h.style.color = "#ff938a";
    const close = document.createElement("button");
    close.type = "button";
    close.textContent = "Close (Esc)";
    close.style.cssText = "font:inherit;padding:4px 12px;cursor:pointer";
    close.addEventListener("click", hide);
    head.append(h, close);
    const pre = document.createElement("pre");
    pre.textContent = text;
    pre.style.cssText = "margin:0;white-space:pre-wrap";
    const note = document.createElement("p");
    note.textContent = "Fix the problem and save: the page updates automatically.";
    note.style.cssText = "color:#9198a1;margin-top:16px";
    box.append(head, pre, note);
    document.body.append(box);
    close.focus();
  }

  addEventListener("keydown", (e) => {
    if (e.key === "Escape") hide();
  });
  let current = null, moduleURL, options, panel, lastBuild = "initial", loadMs = 0;
  function inspect() {
    const data = current?.__dev?.inspect();
    return { version, update: lastBuild, mountMs: loadMs, ...data };
  }
  function draw() {
    if (!panel || panel.hidden) return;
    const info = inspect();
    const lines = [
      "Build " + info.version + "  ·  " + info.update + "  ·  " + info.mountMs + " ms",
      "Path   " + (info.route || location.pathname),
    ];
    if (info.components) {
      lines.push("", "COMPONENTS (" + info.components.length + ")", ...info.components);
      lines.push("", "SIGNALS (" + info.signals.length + ")");
      for (const cell of info.signals) {
        const value = typeof cell.value === "string" ? JSON.stringify(cell.value) : String(cell.value);
        lines.push(cell.name + "  " + cell.type + " = " + value.slice(0, 200));
      }
      lines.push("", "EFFECTS (" + info.effects.length + ")", ...info.effects.map((n, i) => "#" + (i + 1) + "   " + n + " runs"));
      lines.push("", "LISTENERS (" + info.listeners.length + ")", ...info.listeners);
    } else lines.push("No instrumented DOM entry");
    panel.querySelector("pre").textContent = lines.join("\n");
  }
  function toggle() {
    if (!panel) {
      panel = document.createElement("aside");
      panel.hidden = true;
      panel.setAttribute("aria-label", "RuneScript DevTools");
      panel.style.cssText = "position:fixed;right:12px;bottom:12px;z-index:2147483646;background:#111c2c;color:#eff6ff;max-height:75vh;overflow:auto;width:min(380px,85vw);border:1px solid #536276;border-radius:10px;padding:16px;box-shadow:0 6px 36px #0005;font:13px/1.6 monospace";
      const close = document.createElement("button");
      close.textContent = "Close";
      close.style.cssText = "float:right;cursor:pointer";
      close.onclick = toggle;
      const title = document.createElement("strong");
      title.textContent = "RuneScript DevTools";
      title.style.color = "#7eeac5";
      const pre = document.createElement("pre");
      pre.style.cssText = "white-space:pre-wrap;overflow-wrap:anywhere;color:inherit;font:inherit";
      panel.append(close, title, pre);
      document.body.append(panel);
    }
    panel.hidden = !panel.hidden;
    clearInterval(toggle.timer);
    if (!panel.hidden) {
      draw();
      toggle.timer = setInterval(draw, 250);
    }
  }
  function start(app, url, opts) {
    current = app;
    moduleURL = url;
    options = opts;
    const started = performance.now();
    try {
      const code = app.run(options);
      loadMs = Math.round((performance.now() - started) * 100) / 100;
      draw();
      return code;
    } catch (e) {
      showError("Runtime error", e.message || String(e));
    } finally {
      app.__dev?.finish();
    }
  }
  window.__runescript = { showError, start, inspect, toggle };
  addEventListener("keydown", e => {
    if (e.altKey && e.shiftKey && e.code === "KeyR") {
      e.preventDefault();
      toggle();
    }
  });
  addEventListener("error", e => {
    if (e.error) showError("Runtime error", e.error.message || String(e.error));
  });
  async function styles(ev) {
    const links = Array.from(document.querySelectorAll('link[rel~="stylesheet"]')).filter(link => {
      const url = new URL(link.href);
      return url.origin === location.origin && ev.styles.includes(decodeURIComponent(url.pathname));
    });
    if (!links.length) return location.reload();
    await Promise.all(links.map(link => new Promise((resolve, reject) => {
      const next = link.cloneNode();
      const url = new URL(link.href);
      url.searchParams.set("__rs", ev.version);
      next.href = url;
      next.onload = () => { link.remove(); resolve(); };
      next.onerror = () => { next.remove(); reject(new Error("Stylesheet failed: " + url.pathname)); };
      link.after(next);
    })));
    lastBuild = "CSS";
    draw();
  }
  async function update(ev) {
    const first = server === null;
    const restarted = !first && server !== ev.server;
    if (!first && !restarted && version === ev.version) return;
    const skipped = !first && ev.version !== version + 1;
    server = ev.server;
    version = ev.version;
    for (const w of ev.warnings) console.warn(w);
    if (first && ev.devtools) toggle();
    if (!ev.ok) return showError("Compile error", ev.errors.join("\n"));
    if (first) return;
    hide();
    if (restarted || skipped || ev.reload) return location.reload();
    if (ev.styles) return styles(ev);
    if (!current?.__hot) return location.reload();
    const url = new URL(moduleURL, location.href);
    url.searchParams.set("__rs", ev.version);
    const next = await import(url.href);
    if (!next.__hot) return location.reload();
    const state = current.__dev.snapshot();
    const focused = document.activeElement?.id;
    current.__dev.dispose();
    next.__dev.restore(state);
    lastBuild = "HMR";
    start(next, moduleURL, options);
    if (focused) document.getElementById(focused)?.focus();
  }
  let pending = Promise.resolve();
  const events = new EventSource("/__runescript/events");
  events.addEventListener("build", m => {
    pending = pending.then(() => update(JSON.parse(m.data))).catch(e => showError("Hot update failed", e.message));
  });
})();
