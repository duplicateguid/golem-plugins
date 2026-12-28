# Documentation site

This folder is a [Hugo](https://gohugo.io) site using the
[arcane-docs](https://github.com/duplicateguid/arcane-docs) theme. Go, Hugo and Dart Sass are pinned in the
repository's `mise.toml`. The `docs:*` tasks run Hugo through `mise exec`, which installs the pinned versions on
first use, so mise needs to be installed but not activated in your shell.

| Task | Does |
|---|---|
| `task docs:serve` | Live-reloading site at http://localhost:1313 |
| `task docs:build` | Builds into `docs/public`. Any Hugo warning fails the build. |

The `Docs` workflow (`.github/workflows/docs.yaml`) runs the same build on every pull request that touches `docs/`.
It deploys to GitHub Pages on a push to `main` only when the repository is public; then set
Settings > Pages > Source to "GitHub Actions".

## The theme version

A build rewrites `go.mod`, adding a `require` line for the theme's newest release. Do not commit that change, or
`go.sum`: leaving them out is what keeps the site on the newest theme. Restore the file with
`git checkout -- docs/go.mod`.

## Layout

| Path | Contents |
|---|---|
| `hugo.toml` | Site settings: title, description, links and the theme import |
| `go.mod` | The site's module name and Go version; it names no dependency |
| `content/_index.md` | Home page, which the theme redirects to the docs |
| `content/docs/` | Documentation pages, in Markdown |

## Writing pages

- Start each page with front matter holding its `title`, a one-line `description`, an `icon` (a Google Material icon
  name) and a `weight`; the theme renders the title as the page heading, so the Markdown starts at `##`.
- A page is in the sidebar by being under `content/docs/`. Its folder gives its section (a folder's `_index.md` is the
  section page), and `weight` orders it among its neighbours.
- Link to another page by its file, relative to the current one: `[config](config.md#targets)`. The build fails on a
  link that matches no page or heading.
- Link to files outside `docs/` with a full GitHub URL.

The theme's [README](https://github.com/duplicateguid/arcane-docs#readme) covers the rest: its settings, shortcodes
and how to change the look in one site.
