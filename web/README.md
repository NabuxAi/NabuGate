# NabuGate Console (`web/`)

A web admin console for the NabuGate AI gateway — the **NabuGate console** screen
from the *NabuGen* design, implemented as a React + Vite SPA. Bilingual
(Persian RTL and English LTR), built on the NabuDesk design language
(indigo-to-violet brand gradient, slate neutrals, emerald/amber/violet statuses).

## Screens

Three surfaces share one bundle and one design system:

| Surface | Path | What it is |
| --- | --- | --- |
| **Landing** | `/`, `/fa`, `/en`, `/ar` | Public home page: hero with a live routing demo, a first-visit intro video, provider/model marquee (from `/api/public/models`), features, setup snippets per tool, pricing, FAQ. |
| **Docs** | `/docs`, `/en/docs`, `/ar/docs`, and inside the console | Searchable section nav, "on this page" rail, prev/next; one content file per language in `src/views/docs/`. |
| **Console** | `/panel/…` (users), `/admin/…` (admins) | Dashboard, balance & usage, plans, payments, API keys, providers, models, requests, integration, profile, security; admins also get global usage, users, access requests, agents & flows, system keys. |

## Languages

Persian (`fa`, right-to-left, the default), English (`en`, left-to-right) and
Arabic (`ar`, right-to-left). `src/i18n/index.jsx` holds the language provider,
`useT()` and the locale-aware formatters (`fmtInt`, `usd`, `fmtDate` …). Each
component keeps its own dictionary next to the markup that uses it. A missing
key falls back to Persian. The language comes from `?lang=`, a `/fa`, `/en` or
`/ar` path prefix, the saved choice, or the browser, in that order;
`index.html` applies it before first paint so the page never flips direction
after loading. Docs prose is still Persian and English; Arabic readers see the
Persian article when an Arabic file is not there. The landing page, including
the intro video, is translated.

## Develop

```bash
cd web
npm install
npm run dev      # http://localhost:5173
npm run build    # → dist/  (static bundle + .br/.gz copies)
npm run preview  # serve the built bundle
```

The bundle is static, so it can be served by the gateway, a static host, or
Coolify. `npm run build` also writes a Brotli (`.br`) and gzip (`.gz`) copy of
every text asset (`compress-dist.mjs`), which the gateway serves to clients that
accept them.

### Load performance

- **Fonts are self-hosted** (`src/styles/fonts.css`, from `@fontsource-variable/*`):
  one variable file per script, only the subsets the pages use. Do not add a
  Google Fonts `<link>` back: a stylesheet in `<head>` blocks rendering, and
  where Google is slow or filtered the page did not render at all. The
  pre-paint script preloads the current language's text font (the build fills
  in its hashed name, see `vite.config.js`).
- **Code splitting:** the landing page and React are the first download; the
  docs (and each language's prose), the sign-in form and the console (all its
  views in one chunk, so moving between them is instant) are loaded when their
  route opens. `App.jsx` starts the current route's chunks at boot, in parallel.
- **Caching:** files under `assets/` are hashed and served
  `Cache-Control: immutable` for a year; `index.html` is `no-cache` with an ETag,
  so a return visit re-checks one small file and downloads nothing else.

## Served by the gateway (`/admin/`)

The built bundle is committed to `web/dist/` and embedded into the gateway
binary (`web/embed.go`, `//go:embed all:dist`), so a running gateway serves the
console at **`/admin/`** with no extra process:

```bash
go run ./cmd/gateway -config config.yaml   # then open http://localhost:8080/admin/
```

Only the static shell is served openly; every piece of live gateway data still
comes from the auth-guarded `/v1/*` endpoints, so the console carries the admin
key when it calls them. If `web/dist/` is missing (bundle not built), the
gateway simply skips mounting `/admin/` and behaves exactly as before.

**After changing the console sources, rebuild and re-commit the bundle** so the
embedded copy stays in sync:

```bash
cd web && npm run build   # regenerates web/dist/ (committed)
```

## Stack

React 18 + Vite 5, no router (lightweight `useState` view switch), no UI
framework — styling is plain CSS driven by design tokens in
`src/styles/tokens.css` (day and night themes), refined by `polish.css` and
`shell.css`; the landing and docs pages add `landing.css` and `docs.css`. Icons
are inline SVG (`src/components/Icon.jsx`). Fonts: Vazirmatn for Persian,
Inter for English, JetBrains Mono for code, self-hosted (see above).

### Additional interface languages

The language picker accepts the ISO 639-1 registry (184 codes), while Persian,
English and Arabic retain their existing built-in routes. Additional languages
use `?lang=xx` and a persisted language preference. The offline JSON packs in
`src/i18n/catalogs/` are loaded only when selected. Partial packs are labeled
as such. Missing static UI strings can be translated by the on-device browser
Translator API when that language pair is supported; otherwise English is
used and a fallback notice is displayed. Browser translation does not translate
customer data, request bodies, credentials, or arbitrary API responses.
The browser API is not universal across devices or languages.

To audit or extend the offline static-string catalog:

```sh
node scripts/generate-locales.mjs --check
node scripts/generate-locales.mjs --extract
# Configure NABU_TRANSLATION_BASE_URL, NABU_TRANSLATION_API_KEY and
# NABU_TRANSLATION_MODEL using your existing secure environment, then:
node scripts/generate-locales.mjs --languages=fr,es --max-batches=20
# Explicit --all iterates every additional registered language, with a batch cap.
npm run build
python3 scripts/smoke-i18n.py --chrome /path/to/chrome
```

Generation consumes model requests only when explicitly invoked. The script
preserves validated existing translations, validates placeholders and saves
completed batches. Static dictionary coverage is not equivalent to full
localization of documentation, JSX-rich text, or deployment-provided metadata.
For custom plans, set `name_i18n` and `description_i18n` in the plan configuration.
