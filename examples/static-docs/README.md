# RuneScript documentation

Build the guide, language specification, roadmap and performance plan from
the repository root with Go alone.

```sh
go run ./cmd/runescript build --target web examples/static-docs
```

Open `examples/static-docs/dist/docs.html` directly in a browser or serve the
output directory over HTTP. All internal links and styles use relative paths.

For a [clean rebuild](../../README.md#build-the-documentation-site), remove the generated
`examples/static-docs/dist/` directory first or use `-o` to choose a fresh destination.

## Updating the content

Edit the Markdown in [docs](../../docs/). The [guide index](../../docs/guide/README.md)
supplies chapter order, titles and summaries. Run these commands from the
repository root with Node or Bun and commit the updated `content/` files.

```sh
node examples/static-docs/tooling/sync.mjs
node examples/static-docs/tooling/sync.mjs --check
```

The script converts documentation links to site routes and repository links
to GitHub. It explicitly selects public project documents. The
[benchmark fixture](../../bench/fixtures/runescript-docs/) preserves the
original two-page workload for the Astro comparison.

The optional `docs` section of `runescript.web.json` names the project-relative
Markdown directory and the shared HTML layout, and supplies the index title
and description. Each `<lowercase-slug>.md` becomes one chapter. The YAML
front matter requires non-empty strings for `title`, `description`,
`summary`, `section`, and `source`, plus a signed 32-bit integer `order`.
Use `Guide`, `Reference`, or `Project` for `section`. The index sorts by
`order` and breaks ties by URL.

Layouts use Go's build-time HTML templates. Use `.IsIndex` to choose the
page layout, `.Chapters` for navigation, `.Headings` for links to level-two
and level-three headings, and `.Content` for rendered Markdown. Metadata is
escaped as text, and raw HTML in Markdown is omitted. A project can mix
this collection with existing RuneScript browser entries under `pages`.

## Optional syntax highlighting and copy buttons

From `examples/static-docs/tooling`, run:

```sh
bun install --frozen-lockfile
bun run build
```

The script runs the RuneScript web build and publishes the result to
`dist-enhanced/`. RuneScript compiles SCSS natively to one shared stylesheet.
Shiki highlights code blocks using the repository's VS Code grammar for
RuneScript. Bun bundles the Alpine copy buttons for pages with code.
Use `bun run build --source-map` to include CSS and browser source maps.
