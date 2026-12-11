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

`apps/web` reads the catalogue (products, categories, offers) from the API at
build time; `astro dev` reads it on every request. The data layer lives in
`apps/web/src/lib/catalog.ts` — pages never see the wire shapes.

The API must be running whenever the site is built or developed:

```bash
pnpm api     # terminal 1 — http://localhost:8080
pnpm dev     # terminal 2
pnpm build   # fails with the unreadable URL if the API is down
```

`PUBLIC_API_URL` overrides the API location (default `http://localhost:8080`):

```bash
PUBLIC_API_URL=https://api.example.com pnpm build
```

Product pictures arrive either as absolute Sanity CDN URLs (the default mode) or
as root-relative `/media/...` URLs (the JSON mode). The storefront serves the
monorepo `media/` folder itself, so those relative URLs work in development and
production: the dev server mounts it through a Vite middleware and `pnpm build`
copies it to `apps/web/dist/media`. The CDN URLs are used untouched, which keeps
the API host and the media host out of the code.

## Design constraints

Fixed by the client — do not change:

- Background `#010D26`, body text `#F2F2F2`
- Cards and navbar/footer `#2E97F2`
- `h1` `#2E97F2`
- Card titles `#000000`, card text `#0A2033`
- Image radius `8px`, card radius `12px`
- Navbar `padding-block: 15px`, shrinks to `10px` on scroll
