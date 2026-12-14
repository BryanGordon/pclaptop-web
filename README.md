# PC Laptop — monorepo

E-commerce for a laptop and tech hardware store. The front-end is built; the Go
API serves the catalogue from JSON files through a store port that can later be
backed by Supabase or a CMS without touching the client.

## Stack

| Area | Tech |
| --- | --- |
| Front-end | Astro 7, TypeScript, GSAP, Svelte (islands only) |
| Lint | ESLint 10 + neostandard (+ eslint-plugin-astro) |
| Back-end | Go 1.27, standard library HTTP + JSON files |
| CMS | Sanity Studio 7 (`apps/studio`) |
| Contract | `@pclaptop/contracts` — zod generated from the Go structs for every API response |

## Layout

```text
.
├── apps/
│   ├── web/            # Astro front-end
│   │   ├── src/
│   │   │   ├── components/
│   │   │   ├── layouts/
│   │   │   ├── pages/
│   │   │   └── styles/   # tokens.css (design tokens) + global.css
│   │   └── astro.config.mjs
│   ├── api/            # Go API (see apps/api/README.md)
│   │   ├── cmd/            # api (entrypoint) + gen-schema (structs → JSON Schema)
│   │   ├── internal/       # catalog (domain), catalogschema (generated), store, httpapi
│   │   └── data/           # JSON files, git-ignored content (none committed yet)
│   └── studio/         # Sanity Studio for the catalogue
├── packages/
│   └── contracts/      # @pclaptop/contracts — zod wire contract
├── media/              # Source images (banners, pcs, monitores, ...)
└── odd/tasks/          # Feature specs + task log
```

## Requirements

- Node `>= 22.23.4`
- pnpm `>= 10` (pinned to `pnpm@10.7.0` via `packageManager`)
- Go `>= 1.27` for the API (`go version`; tested with 1.27.3)

The workspace is declared in `pnpm-workspace.yaml`; `pnpm-lock.yaml` is the only lockfile.

## Commands

Run from the repository root:

```bash
pnpm install

# front-end
pnpm dev         # http://localhost:4321
pnpm lint
pnpm lint:fix
pnpm build       # output in apps/web/dist

# CMS
pnpm studio            # Sanity Studio in development
pnpm studio:build      # production build of the Studio
pnpm studio:typecheck  # tsc --noEmit for the Studio
pnpm studio:deploy     # deploy the Studio to Sanity

# back-end
pnpm api         # http://localhost:8080
pnpm api:test    # go test ./...
pnpm api:build   # apps/api/bin/api

# contract
pnpm gen               # structs → JSON Schema → zod (run after changing a Go struct)
pnpm gen:check         # fail if either generated artifact is stale
pnpm contracts:typecheck
pnpm contracts:check   # validates the running API against the zod schemas
```

`astro check` is wired as `pnpm check`, but it currently exits silently in this
environment (see `odd/tasks/pclaptop-ecommerce.md`).

## Assets

Images live in `media/` at the repo root and are imported with the `@media` alias:

```astro
---
import hero from '@media/banners/hero_pc.webp';
---

<img src={hero.src} alt="..." width="1052" height="591" />
```

The catalogue itself comes from the API. In the Sanity-backed mode the product
pictures are absolute `cdn.sanity.io` URLs; the JSON mode serves them from
`media/` at the repo root, which the storefront publishes at `/media/*` (see
below). Both arrive as data and are rendered as they come.

## Catalogue data

`apps/web` reads the catalogue (products, categories, offers) from the API on
every request: the catalogue routes render on demand and only the pages that do
not touch the catalogue are prerendered. The data layer lives in
`apps/web/src/lib/catalog.ts` — pages never see the wire shapes.

The API must be running to develop and to serve the deployed site:

```bash
pnpm api     # terminal 1 — http://localhost:8080
pnpm dev     # terminal 2
```

`PUBLIC_API_URL` is the absolute API location the server uses (the catalogue and
the revalidate route); it defaults to `http://localhost:8080`. It is inlined at
build time, so changing it in production means a redeploy:

```bash
PUBLIC_API_URL=https://api.example.com pnpm build
```

In the browser, `PUBLIC_BROWSER_API_URL` sets the base: `apps/web/netlify.toml`
sets it to `/` so the browser calls the storefront origin, where `/api/v1/*` is
proxied to the API. That keeps the session cookie first-party and is what makes
the login survive the redirect to `/cuenta`. Development and `astro preview`
leave it unset, so the browser talks to `PUBLIC_API_URL` directly.

A build no longer needs the API: on-demand routes are not rendered while
building. The API must be reachable **when the site is served**, because that is
when the pages ask for data.

Product pictures arrive either as absolute Sanity CDN URLs (the default mode) or
as root-relative `/media/...` URLs (the JSON mode). The storefront serves the
monorepo `media/` folder itself, so those relative URLs work in development and
production: the dev server mounts it through a Vite middleware and `pnpm build`
copies it to `apps/web/dist/media`. The CDN URLs are used untouched, which keeps
the API host and the media host out of the code.

## Deploy (Netlify)

The storefront deploys to Netlify with `@astrojs/netlify`. `apps/web/netlify.toml`
holds the build settings; the adapter emits the SSR function and the middleware
through Netlify's Frameworks API. The one hand-written rule is the `/api/v1/*`
proxy to the API host described above.

1. Create the site from this repository and set **Base directory** to `apps/web`.
   That setting cannot live in `netlify.toml`: Netlify has to know the base
   before it reads the file. Netlify detects `pnpm-workspace.yaml` at the
   repository root and installs from there.
2. Environment variables:

   | Name | Scope | Value |
   | --- | --- | --- |
   | `PUBLIC_API_URL` | build | public URL of the Go API |
   | `REVALIDATE_SECRET` | functions | shared secret, identical to the API's `PCL_REVALIDATE_SECRET` |

   The Go API cannot run on Netlify — it is a long-lived process. It needs its
   own public host; Netlify only needs to reach it. `apps/web/netlify.toml`
   proxies `/api/v1/*` to that host, so the browser never calls the API
   cross-site and the `SameSite=Lax` session cookie works. Update the `to` value
   there when the API host changes.

### How a publish reaches the site

Sanity → project → **API** → **Webhooks**, create a webhook per dataset:

- **URL**: `https://<site>/api/revalidate`
- **Dataset**: `production`
- **Trigger**: create, update, delete
- **HTTP method**: POST
- **HTTP header**: `x-revalidate-secret: <REVALIDATE_SECRET>`
- **Leave “trigger on drafts” off** (the default): publishing a draft is what should
  reach the site.
- **Filter**:

  ```groq
  coalesce(after()._type, before()._type) in ["product", "category", "filterVocabulary"]
  ```

- **Projection**:

  ```groq
  {
    "operation": delta::operation(),
    "_type": coalesce(after()._type, before()._type),
    "slug": coalesce(after().slug.current, before().slug.current),
    "category": coalesce(after().category->slug.current, before().category->slug.current),
    "previousCategory": before().category->slug.current
  }
  ```

The projection is not optional, and neither is `coalesce`. A raw document sends
`category` as a reference the site cannot resolve, so the handler would purge
only the catalogue listings. On delete there is no “after” document, so
`before()` is the only way to learn which page to purge; and a product moved
between categories would leave the old category page stale without
`previousCategory`.

The handler has two steps and the order is the point: **flush the API cache
first, purge the pages second**. Purged pages are regenerated by the next
visitor; if the API still holds the old catalogue, they would be rebuilt from
old data and cached for another day with a fresh timestamp. When the flush fails
the handler answers 502 and purges nothing.

Caching is layered, and each layer has one owner:

| Layer | Lifetime | Invalidated by |
| --- | --- | --- |
| Browser HTML | `max-age=0, must-revalidate` | always revalidates; nothing to purge |
| Netlify CDN HTML | 24 h (`maxAge` in each page) | the webhook, by tag |
| API catalogue | 60 s (`PCL_SANITY_CACHE_TTL`) | the webhook, by flush |
| `/_astro/*` | 1 year, immutable | the filename changes with the content |

The 24 h page TTL is only a safety net for a webhook that never arrived; the
webhook is what makes a publish visible.

## Design constraints

Fixed by the client — do not change:

- Background `#010D26`, body text `#F2F2F2`
- Cards and navbar/footer `#2E97F2`
- `h1` `#2E97F2`
- Card titles `#000000`, card text `#0A2033`
- Image radius `8px`, card radius `12px`
- Navbar `padding-block: 15px`, shrinks to `10px` on scroll
