import {
  copyFileSync, cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync,
  renameSync, rmSync, writeFileSync,
} from "node:fs";
import { basename, dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { defaultTreeAdapter as tree, parse, parseFragment, serialize } from "parse5";
import { createHighlighter } from "shiki";

const here = fileURLToPath(new URL(".", import.meta.url));
const example = resolve(here, "..");
const repo = resolve(example, "../..");
const { positionals, values } = parseArgs({
  allowPositionals: true,
  options: { "source-map": { type: "boolean" } },
});
if (positionals.length > 1) throw new Error("usage: bun run build [--source-map] [output-directory]");
const output = positionals[0] ? resolve(positionals[0]) : join(example, "dist-enhanced");
if (existsSync(output)) throw new Error(`Output already exists: ${output}`);

const parent = realpathSync(dirname(output));
const work = mkdtempSync(join(parent, ".runescript-docs-"));
const stage = join(work, "site");

function elements(node, tag) {
  const found = node.tagName === tag ? [node] : [];
  for (const child of node.childNodes ?? []) found.push(...elements(child, tag));
  return found;
}

function attribute(node, name) {
  return node.attrs.find(attr => attr.name === name);
}

function codeText(node) {
  return node.nodeName === "#text" ? node.value : (node.childNodes ?? []).map(codeText).join("");
}

try {
  const source = join(work, "source");
  const sheets = join(source, "styles");
  mkdirSync(sheets, { recursive: true });
  mkdirSync(join(source, "public"));
  cpSync(join(example, "content"), join(source, "content"), { recursive: true });
  copyFileSync(join(here, "styles.scss"), join(sheets, "docs.scss"));
  copyFileSync(join(example, "public/docs.css"), join(sheets, "base.css"));
  const manifest = JSON.parse(readFileSync(join(example, "runescript.web.json"), "utf8"));
  writeFileSync(join(source, "runescript.web.json"), JSON.stringify({ ...manifest, styles: ["styles/docs.scss"] }));
  const layout = readFileSync(join(example, "layout.html"), "utf8");
  writeFileSync(join(source, "layout.html"), layout.replace('<link rel="stylesheet" href="{{if not .IsIndex}}../{{end}}docs.css">', "<!-- runescript -->"));
  const flags = values["source-map"] ? ["--source-map"] : [];
  const built = Bun.spawnSync(["go", "run", "./cmd/runescript", "build", "--target", "web", ...flags, "-o", stage, source], {
    cwd: repo,
    stdout: "inherit",
    stderr: "inherit",
  });
  if (built.exitCode !== 0) throw new Error(`RuneScript build failed with exit code ${built.exitCode}`);

  const assets = join(stage, "assets");
  mkdirSync(assets);
  const bundle = await Bun.build({
    entrypoints: [join(here, "chapter.ts")],
    outdir: assets,
    naming: "chapter-[hash].[ext]",
    target: "browser",
    format: "iife",
    minify: true,
    sourcemap: values["source-map"] ? "linked" : "none",
  });
  const entry = bundle.outputs.find(file => file.kind === "entry-point");
  if (!bundle.success || !entry) throw new Error("Bun did not emit a chapter entry");

  const grammar = JSON.parse(readFileSync(join(repo, "editors/vscode/syntaxes/runescript.tmLanguage.json"), "utf8"));
  const languages = new Map(Object.entries({
    as3: "actionscript-3", sh: "bash", js: "javascript",
    powershell: "powershell", json: "json", html: "html", lua: "lua",
  }));
  const highlighter = await createHighlighter({
    themes: ["github-light", "github-dark"],
    langs: [{ ...grammar, name: "runescript" }, ...languages.values()],
  });
  languages.set("runescript", "runescript");
  try {
    for (const file of readdirSync(join(stage, "docs"))) {
      if (!file.endsWith(".html")) continue;
      const chapterPath = join(stage, "docs", file);
      const chapter = parse(readFileSync(chapterPath, "utf8"));
      if (!elements(chapter, "pre").length) continue;
      for (const pre of elements(chapter, "pre")) {
        const code = pre.childNodes.find(node => node.tagName === "code");
        if (!code) continue;
        const language = attribute(code, "class")?.value.replace(/^language-/, "");
        const lang = languages.get(language) ?? "text";
        const highlighted = parseFragment(highlighter.codeToHtml(codeText(code).replace(/\n$/, ""), {
          lang,
          themes: { light: "github-light", dark: "github-dark" },
        })).childNodes[0];
        const wrapper = parseFragment(
          '<div class="code-example" x-data="codeCopy"><button type="button" x-cloak x-on:click="copy" x-text="copied ? \'Copied\' : \'Copy code\'">Copy code</button></div>',
        ).childNodes[0];
        tree.appendChild(wrapper, highlighted);
        tree.insertBefore(pre.parentNode, wrapper, pre);
        tree.detachNode(pre);
      }
      const script = parseFragment(`<script defer src="../assets/${basename(entry.path)}"></script>`).childNodes[0];
      tree.appendChild(elements(chapter, "body")[0], script);
      writeFileSync(chapterPath, serialize(chapter));
    }
  } finally {
    highlighter.dispose();
  }
  renameSync(stage, output);
  console.log(`Built enhanced static docs in ${output}`);
} finally {
  const resolved = realpathSync(work);
  if (dirname(resolved) !== parent || !basename(relative(parent, resolved)).startsWith(".runescript-docs-")) {
    throw new Error("Unexpected temporary build directory");
  }
  rmSync(resolved, { recursive: true, force: true });
}
