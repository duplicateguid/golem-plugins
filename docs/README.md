# Documentation site

This folder is a [Hugo](https://gohugo.io) site using the [E25DX](https://github.com/dumindu/E25DX) theme, with
[Pagefind](https://pagefind.app) for search. Hugo and Pagefind are pinned in the repository's `mise.toml`
The `docs:*` tasks run them through `mise exec`, which
installs the pinned versions on first use, so mise needs to be installed but not activated in your shell.

| Task | Does |
|---|---|
| `task docs:serve` | Live-reloading site at http://localhost:1313. Search is not available here. |
| `task docs:build` | Builds into `docs/public` and indexes it for search. Any Hugo warning fails the build. |
| `task docs:preview` | Builds with search and serves `docs/public` at http://localhost:1414. |

The `Docs` workflow (`.github/workflows/docs.yaml`) runs the same build on every pull request that touches `docs/`.
It deploys to GitHub Pages on a push to `main` only when the repository is public; then set
Settings > Pages > Source to "GitHub Actions".

## Layout

| Path | Contents |
|---|---|
| `hugo.toml` | Site config: title, description, menu, theme module import |
| `go.mod`, `go.sum` | Hugo module requirements; the theme version is pinned here (`hugo mod get -u` to update) |
| `content/_index.md` | Home page (its sections come from `data/en/home/`) |
| `content/docs/` | Documentation pages, in Markdown |
| `data/en/docs/sidebar.yml` | Sidebar groups and their order; a page only appears in the sidebar once listed here |
| `data/en/home/` | Home page blocks: `hero.yaml`, `bento.yaml`, `card-grid.yaml` |
| `assets/logo.svg`, `assets/hero.svg` | Header logo and home page hero image |
| `static/` | `manifest.json` and `sw.js`, copied from the theme with this site's names |
| `assets/css/custom.css` | Site CSS, loaded after the theme's |
| `config/development/hugo.toml` | Settings for `hugo server` only: search is off, since Pagefind only indexes a build |
| `layouts/` | Overrides of theme templates (below) |

## Writing pages

- Start each page with front matter holding its `title`; the theme renders the title as the page heading, so the
  Markdown starts at `##`.
- Link to another page by its file, relative to the current one: `[config](config.md#targets)`. The build turns it into
  the page's URL and fails on a link that matches no page, so links work on GitHub and on the site.
- Link to files outside `docs/` with a full GitHub URL.
- Add the page to `data/en/docs/sidebar.yml` with its `title` and `page` (its content path, for example
  `/docs/config`).

## Theme overrides

E25DX does not build on current Hugo as released: it uses `.Site.Data`, which Hugo 0.156 removed, and several fields
deprecated since (`site.LanguageCode`, `.Params.description`, `.Params.summary`). It also has no template for section
pages. These files in `layouts/` shadow the theme's copies with those fixes:

| File | Change from the theme |
|---|---|
| `single.html`, `home.html` | `hugo.Data`, `site.Language.Locale`, `.Description`; the subtitle comes from `lead` in front matter instead of `summary`; `assets/css/custom.css` is added after the theme's CSS; `single.html` loads Mermaid when needed |
| `list.html` | New: the same as `single.html`, for section pages (`_index.md`) |
| `_partials/site/left-sidebar.html`, `_partials/main-content/footer.html` | Read the sidebar from `hugo.Data` through `_partials/docs/sidebar-items.html`, which also accepts a `page` path per entry instead of deriving the URL from the title |
| `_partials/docs/sidebar-items.html` | New: flattens `sidebar.yml` into links; fails the build on an unknown `page` |
| `_partials/main-content/nav.html`, `_partials/components/theme-dropdown.html` | `hugo.Data` |
| `_markup/render-link.html` | Resolves links to `.md` files to page URLs and fails on broken ones; external links open in a new tab, as in the theme |
| `_markup/render-codeblock-mermaid.html`, `_partials/docs/mermaid.html` | New: render ```` ```mermaid ```` blocks in a zoom, pan and fullscreen viewer. Mermaid 13 with the ELK layout is self-hosted from `assets/js/mermaid/` (see its README) and loaded only on pages with a diagram; a site without that folder fails the build if a page uses Mermaid |
| `_shortcodes/archify.html` | New: embeds an Archify diagram built into `static/diagrams/<name>/` (see `diagrams/README.md`, in repositories that have Archify diagrams) |
| `_partials/sections/bento.html`, `bento-card-body.html` | A home page bento card with a `link` is a link |
| `_markup/render-image.html` | New: resolves an image to a page resource or an asset (`assets/`, or a folder mounted there in `hugo.toml`) and fails on a missing one |

These overrides are the same in every repository that uses this setup, and are meant to move into `gol generate docs`.
