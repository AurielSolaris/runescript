import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { dirname, posix, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const site = dirname(fileURLToPath(new URL("../layout.html", import.meta.url)));
const repo = resolve(site, "../..");
const read = path => readFileSync(resolve(repo, path), "utf8").replaceAll("\r\n", "\n");
const index = "docs/guide/README.md";
const pages = new Map();
function add(source, slug, section, title, summary) {
  pages.set(source, { slug, section, title, summary, order: pages.size, source });
}

add(index, "guide", "Guide", "Guide overview", "Browse the complete guide in reading order.");
for (const match of read(index).matchAll(/^\d+\. \[(.+?)\]\((\d+-(.+?)\.md)\)(.*)$/gm)) {
  const [, label, file, slug, detail] = match;
  const title = label.replaceAll("`", "");
  const summary = detail.replace(/^(: | covers )/, "").replaceAll("`", "") || {
    trace: "Print values from a running program.",
    "coming-from-actionscript": "Compare declarations, types and control flow with AS3.",
  }[slug] || title;
  add("docs/guide/" + file, slug, "Guide", title, summary);
}
add("docs/LANGUAGE_SPEC.md", "language-spec", "Reference", "Language specification", "Syntax, type rules and execution semantics.");
add("docs/ROADMAP.md", "roadmap", "Project", "Roadmap", "Milestones and implementation status.");
add("docs/PERFORMANCE_PLAN.md", "performance-plan", "Project", "Performance and tree-shaking", "Compiler optimizations, benchmarks and runtime performance.");

const expected = new Set();
for (const [source, { slug, ...meta }] of pages) {
  const body = read(source).replace(/^# .+\n/, "")
    .replace(/^Next: .*$/gm, "")
    .replace(/^```actionscript$/gm, "```runescript")
    .replace(/\]\(([^)#:\s]+)(#[^)]*)?\)/g, (_, path, fragment = "") => {
      const target = posix.join(posix.dirname(source), path);
      const page = pages.get(target);
      if (!page && target.startsWith("docs/")) throw Error("Unknown page " + target);
      const url = page ? page.slug + ".html" :
        "https://github.com/AurielSolaris/runescript/" + (path.endsWith("/") ? "tree" : "blob") + "/main/" + target;
      return "](" + url + fragment + ")";
    });
  const fields = { ...meta, description: meta.title + " — " + meta.summary };
  const header = Object.entries(fields).map(([key, value]) => key + ": " + JSON.stringify(value)).join("\n");
  const content = "---\n" + header + "\n---\n\n" + body.trim() + "\n";
  const file = resolve(site, "content", slug + ".md");
  expected.add(slug + ".md");
  if (process.argv.includes("--check")) {
    if (read(file) !== content) throw Error("Out of date: " + file);
  } else writeFileSync(file, content);
}
for (const file of readdirSync(resolve(repo, "docs/guide"))) {
  if (file.endsWith(".md") && !pages.has("docs/guide/" + file)) throw Error("Missing from guide index: " + file);
}
for (const file of readdirSync(resolve(site, "content"))) {
  if (file.endsWith(".md") && !expected.has(file)) throw Error("Unexpected chapter: " + file);
}
