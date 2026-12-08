# Photoly frontend

Vue 3, TypeScript, Vite, Pinia, Tailwind CSS and shadcn-vue; installable as a PWA.

## Setup and API configuration

Use Node.js 26 (matching the Docker build; CI also validates Node.js 24) and pnpm 10.30.1 (pinned in `package.json`). Install pnpm if needed with `npm install -g pnpm@10.30.1`. Run these commands from `photoly_frontend_vue/`:

```sh
pnpm install --frozen-lockfile
pnpm dev
```

The tracked `.env` defaults `VITE_APP_BASE_URL` to `http://localhost:8384` for development. Set it in `.env.local` for development or `.env.production.local` for a standalone production build.

Docker builds default to `/api`: nginx forwards API and media requests to `backend:8084` on the Compose network. Browsers use the address they opened Photoly with, so changing the host's LAN IP does not require rebuilding. The Docker build argument `VITE_APP_BASE_URL` overrides Vite env files; set it explicitly only when hosting the API separately. Vite embeds the value at build time, so changing a running container's environment has no effect. `PUBLIC_BASE_URL` separately controls backend-generated share URLs.

VS Code with Vue (Official), ESLint and Prettier is recommended; see `.vscode/extensions.json`.

## Build and checks

```sh
pnpm typecheck
pnpm lint
pnpm test --run
pnpm test:coverage
pnpm build
pnpm exec playwright install chromium webkit
pnpm test:e2e
```

`pnpm test` without `--run` starts watch mode. Playwright starts its own development server and covers Chromium, WebKit and mobile layouts using mocked APIs. Real backend/model browser tests use the separate opt-in configuration described in [AI operations](../docs/docs/ai-backend-operations.md). `pnpm format` rewrites source/test formatting and is not a read-only check.

On Linux, `CI=1` runs WebKit in GTK mode to avoid stale WebGL screenshots in the headless WPE renderer. Install browser system dependencies with `pnpm exec playwright install --with-deps chromium webkit`, then run `CI=1 xvfb-run -a pnpm test:e2e`. CI generates an HTML report and uploads it with traces and screenshots when tests fail.

## User-facing features

- Smart Search defaults to a single search box. Text matches appear first; semantic results update the ranking when available. Previous search modes remain selectable.
- Photos and videos share the media viewer and similar recommendations. Results belong to each item and expire 30 seconds after leaving; Back to top also collapses them.
- Edit Avatar supports dragging, zoom and keyboard adjustment within a circular preview; the upload is a complete square 512 × 512 JPEG.
- Extract Text provides explicit recognition, editing, saving, copying and unsaved-change prompts. Recognition uses backend Tesseract, independently of model availability.
- Smart Organization tags and galleries have icons, labels and distinct styling. Personal settings provide opt-in, progress, refresh and restoration; administrators set which accounts may use them in User Management.

See [deployment](../README.md), [OCR](../docs/docs/features/extract-text.md) and [Smart Organization](../docs/docs/features/smart-organization.md) for backend requirements and limits.


### Photo maps

The main Map and Gallery map use MapLibre GL JS with OSM raster tiles. The default
projection is a full globe; 2D/3D is shared locally through `photoly-map-projection`.
Returning to 2D restores that map instance's previous flat camera. Photo deep links
still zoom to the requested photo. Dates filter photo markers, heat and visible places.
WebGL initialization failures and context loss switch to a lazily loaded Leaflet map
without changing the stored projection. This preference does not sync across devices.

MapLibre's module worker is bundled explicitly by Vite; keep the existing COOP/COEP
headers when deploying. Map sources are fetched directly by the browser; OSM tiles
are not precached or downloaded for offline use. Retain visible OSM attribution in
both engines and follow https://operations.osmfoundation.org/policies/tiles/.

`public/map-licenses.txt` ships with the app and is linked from every map. After
updating either engine, run `pnpm licenses:maps` and review/commit the resulting
runtime dependency notices. These notices do not change Photoly's AGPL license.

### Media viewing and People caching

The viewer shows its controls and metadata independently of the original image, with a
loading indicator until decoding finishes. Share URLs and QR codes pass the current API
base as `shareBase`; older API clients retain the configured `PUBLIC_BASE_URL` default.

People views stay fresh for 30 seconds and are retained in memory for five minutes (20
queries). Avatar requests are limited to four at a time near the viewport. Face crops
use a five-minute, 8 MiB browser-memory cache and a ten-minute, 32 MiB server-memory cache.
Account changes and relevant edits invalidate browser data; the server checks permissions,
source visibility and content versions before every crop lookup. No face cache is persisted.
