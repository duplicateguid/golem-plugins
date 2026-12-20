# Self-hosted Mermaid

Served from the site itself; nothing is loaded from a CDN. Loaded only on pages with a ```` ```mermaid ```` block
(`layouts/_partials/docs/mermaid.html`).

| File | Source |
| --- | --- |
| `mermaid-elk.min.js` | `mermaid@13.0.0` + `@mermaid-js/layout-elk@13.0.0`, bundled by esbuild 0.28.2 from `entry.mjs` (one IIFE exposing `window.mermaid`, with the ELK layout registered) |
| `svg-pan-zoom.min.js` | `svg-pan-zoom@3.6.2` (`dist/svg-pan-zoom.min.js`) |
| `diagram-viewer.js` | Renders each `figure.diagram-viewer`: zoom, pan, fullscreen, and a re-render when the light/dark theme changes |
| `LICENSES.md` | Licences of every bundled package |

Rebuild after bumping versions:

```sh
npm i mermaid@13 @mermaid-js/layout-elk@13 svg-pan-zoom esbuild
npx esbuild entry.mjs --bundle --minify --format=iife --legal-comments=none \
  --define:process.env.NODE_ENV='"production"' --outfile=mermaid-elk.min.js
```

Update the versions above and refresh `LICENSES.md` at the same time.
