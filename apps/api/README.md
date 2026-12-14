# API (Go)

REST API over the Sanity catalogue, read-only towards the storefront. The data
source sits behind a port, so the CMS reader and the original JSON adapter are
interchangeable: the HTTP layer, the contracts and the front-end never change.

The struct tags in `internal/catalog` are the single source of truth for the wire
shape: they generate the JSON Schema the API validates against and, from it, the
zod contract the front-end uses.

## Layout

```text
apps/api
├── cmd/
│   ├── api/              # entrypoint: config, wiring, graceful shutdown
│   └── gen-schema/       # writes the JSON Schema from the catalog structs
├── internal/
│   ├── catalog/          # domain: Product, Category, Price, Image + rules in struct tags
│   ├── catalogschema/    # generated *.schema.json (embedded) + document validation
│   ├── schemagen/        # reflection: structs → JSON Schema (generator only)
│   ├── config/           # environment → Config (defaults everywhere)
│   ├── store/            # the port: Store interface, Err* sentinels, ProductFilter
│   │   ├── sanitystore/  # default adapter: one GROQ query + a short TTL cache
│   │   └── jsonstore/    # alternative adapter: data/*.json (API-only mode)
│   └── httpapi/          # routes, envelopes, CORS, request log, panic recovery
└── data/                 # JSON files (not committed yet)
```

Only the adapters under `internal/store` know where the catalogue lives.
`cmd/api/main.go` is the single place that chooses one — `sanitystore` by default,
`jsonstore` when `PCL_API_CATALOGUE_SOURCE=json`.

## One source for the shapes

```text
internal/catalog/*.go ──(cmd/gen-schema)──▶ internal/catalogschema/*.schema.json
  structs + jsonschema tags                    │
                                               ├─▶ embedded by the API, which validates
                                               │   every loaded record against it
                                               └─▶ packages/contracts/scripts/gen-contracts.ts
                                                   (deref + json-schema-to-zod)
                                                   ──▶ src/generated.ts
```

- The documents are JSON Schema Draft 2020-12. They are generated and committed,
  so the API build and the front-end build need no generator, and the front-end
  needs no Go toolchain.
- `catalog.Product.Validate()` and `Category.Validate()` marshal the record and
  validate it against the embedded schema, so the server and the contract cannot
  drift apart.
- `product.schema.json` describes the stored product. The input and update
  documents (`product-input`, `product-update`, `category-update`) describe the
  bodies the store used to accept; the store port still references them, so they
  keep being generated and a test keeps their field sets aligned. No HTTP route
  accepts those bodies any more.
- Only the rules a schema cannot express stay in Go (`internal/catalog/validate.go`):
  unique slugs, every product pointing at a declared category and every tag value
  declared in the filter vocabulary.
- `schemagen` and `invopop/jsonschema` are imported by `cmd/gen-schema` only, so
  reflection never reaches the API binary.

zod still cannot run inside Go: the API validates with JSON Schema, and
`packages/contracts` generates its zod from that same document.

### Regenerating

```bash
pnpm gen        # structs → JSON Schema → zod
pnpm gen:check  # fails when either artifact is stale
```

`go test ./...` also fails when the committed schemas drift: `schemagen` regenerates
in memory and compares with the embedded files, so a forgotten `pnpm gen` does not
survive a test run.

## Endpoints

| Method | Path | Answer |
| --- | --- | --- |
| `GET` | `/healthz` | `{ "status": "ok" }` |
| `GET` | `/api/v1/products` (filters and sort below) | `{ "data": [Product], "meta": { "count": n } }` |
| `GET` | `/api/v1/categories` | `{ "data": [Category], "meta": { "count": n } }` |
| `POST` | `/api/v1/auth/login` (body below) | `200`, `{ "data": User }` + `Set-Cookie` |
| `GET` | `/api/v1/auth/me` | `200`, `{ "data": User }` |
| `POST` | `/api/v1/auth/logout` | `204`, clears the session cookie |
| `POST` | `/internal/cache/flush` (secret, below) | `{ "flushed": true }` |

### Operational endpoint

`POST /internal/cache/flush` drops the in-memory catalogue, so the next read asks
Sanity again. It exists only when `PCL_REVALIDATE_SECRET` is set; without it the
path answers `404`, so a cache-buster cannot be reached by guessing. The caller
sends `Authorization: Bearer <PCL_REVALIDATE_SECRET>`; a missing or wrong token
answers `401`, any other method `405`.

The publish webhook is the only caller, and it flushes **before** purging the
cached pages: a page regenerated from a stale catalogue would be cached for
another day with a fresh timestamp, and nothing would look broken.

`{"flushed": false, "reason": ...}` means the active adapter keeps no cache (the
JSON adapter reads files). That is still a `200`: nothing is wrong, there is just
nothing to drop.

The catalogue surface is read-only: the storefront only lists, so a write verb on
either collection answers `405 method_not_allowed` with `Allow: GET`, and the
per-record paths (`/products/{slug}`, `/categories/{slug}`) no longer exist. A
detail page is built from the list it already fetched.

The query string is part of the contract, not decoration. `/api/v1/products`
accepts only these parameters, each at most once except the tag facets, which can
repeat:

| Parameter | Value | Meaning |
| --- | --- | --- |
| `category` | slug | one category |
| `brand` | slug | tag facet |
| `cpu` | slug | tag facet |
| `gpuSeries` | slug | tag facet |
| `ram` | slug | tag facet |
| `storage` | slug | tag facet; a product matches when any of its disks is selected |
| `priceMin`, `priceMax` | number ≥ 0 | bounds on `price.amount` |
| `offer` | `true`/`false` | the editorial offer flag |
| `new` | `true`/`false` | created in the last 30 days |
| `sort` | `name`/`recent` | alphabetical by model / newest `createdAt` first |

Different parameters are ANDed and repeated values of the same facet are ORed, so
`?brand=asus&brand=hp&ram=16` means "Asus or HP, with 16 GB". The price range
always compares `price.amount`, never `offerPrice`, because the client filters by
the price it shows as the reference price.

Without `sort`, the list keeps the store order. `sort=name` orders by the visible
model, case-insensitively; `sort=recent` orders by `createdAt`, newest first.
Ties keep a deterministic order by model and slug.

A typo (`?categroy=…`), an empty value, a repeated single-value parameter, a value
the catalogue vocabulary does not declare, a non-slug tag, a non-numeric or
negative price, `priceMin > priceMax`, or an unknown `sort` value answers
`400 invalid_query` instead of a `200` carrying the whole catalogue. A declared value that matches nothing is still
a `200` with `"count": 0`, because that is a valid filter with no results, not an
error. `/api/v1/categories` accepts no parameters at all; `/healthz` ignores its
query string so probes can add cache-busters. A trailing `?` with nothing after it
is the same URL as no query (RFC 3986), and clients disagree on whether they keep
it, so it answers normally instead of failing.

Every failure uses the same envelope: `{ "error": { "code", "message" } }`, with
codes `invalid_query`, `invalid_body`, `not_found`, `method_not_allowed`,
`payload_too_large`, `unsupported_media_type`, `invalid_credentials`,
`unauthenticated`, `auth_unavailable` and `internal`. Unknown routes and wrong
methods answer JSON too — nothing falls back to plain text.

## Writes

The API does not accept writes. The catalogue is edited in the CMS that feeds the
store, and the API only serves the result: creating, editing and deleting happen
where the data is authored, so no HTTP path can change the catalogue.

The store port (`internal/store`) still declares the write operations because the
JSON adapter implements them, and that path stays usable in the API-only mode.
No route reaches them: `sanitystore` rejects them explicitly, and the JSON adapter
keeps its atomic writes for the day this project runs without a CMS again.

## Authentication

The API proxies Supabase Auth. The browser posts email and password here and
receives an HttpOnly cookie; Supabase access and refresh tokens never reach
JavaScript or `localStorage`.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"user@example.com","password":"secret"}'
```

`POST /api/v1/auth/login` answers `200` with `{ "data": { "id", "email" } }` and
sets `pcl_session` (HttpOnly, `SameSite=Lax`, `Path=/`, `Max-Age` from the
Supabase session). Bad credentials answer `401 invalid_credentials`; missing
Supabase configuration answers `503 auth_unavailable`.

`GET /api/v1/auth/me` accepts that cookie, or `Authorization: Bearer <token>`.
It answers `200` with the same user shape and `401 unauthenticated` when the
token is missing, expired or invalid. `POST /api/v1/auth/logout` answers `204`
and clears the cookie; a stateless access token stays valid until it expires,
but the browser stops carrying it.

Auth requires explicit CORS origins. A wildcard `*` is allowed for the public
catalogue, but it cannot carry credentials, so the browser will not send the
session cookie. The allowed request headers include `Content-Type` and
`Authorization`.

The Astro client reads `PUBLIC_API_URL` at build time; its default is
`http://localhost:8080`. Server-side code (the catalogue and the revalidate
route) uses it as an absolute URL. The browser base is `PUBLIC_BROWSER_API_URL`:
Netlify sets it to `/` (`apps/web/netlify.toml`), so the browser calls the API
through the storefront origin where `/api/v1/*` is proxied and the `SameSite=Lax`
cookie stays first-party. Development and `astro preview` leave it unset and
talk to `PUBLIC_API_URL` directly, as before.

## Where the catalogue comes from

`sanitystore` is the default adapter. It sends one GROQ query to the Content Lake
(`https://<project>.api.sanity.io/v<version>/data/query/<dataset>`) with
`perspective=published`, so an unpublished draft never reaches the storefront, and
it returns the products, the categories and the filter vocabulary together,
projects each document into the wire shape and keeps the answer in memory for
`PCL_SANITY_CACHE_TTL` (60 s). The dataset is public, so reading needs no token;
`PCL_SANITY_TOKEN` exists for a private or rate-limited one.

The storefront is static and reads the catalogue a handful of times per build.
The TTL is what keeps page views from turning into billed requests on the free
plan; a refresh that fails while a copy is cached logs the reason and serves the
copy.

A document the Studio shows as invalid is skipped and named in the log instead of
stopping the process: a draft product without a picture must not take the demo
down. A product whose category or tag is not declared is kept, and the rule it
breaks is logged, because the catalogue is only as correct as the content.

`PCL_API_CATALOGUE_SOURCE=json` switches back to the files below, write path
included.

## Data files (JSON mode)

Only read when `PCL_API_CATALOGUE_SOURCE=json`. `PCL_API_DATA_DIR` (default
`./data`, relative to the process directory).
Three optional files: `categories.json`, `products.json` and `filters.json`. The
JSON adapter loads all three and can rewrite `products.json` and
`categories.json`; `filters.json` is only read, because its values are the
vocabulary the catalogue rules validate against. No route triggers a rewrite
today: writes live in the CMS.

| File | Shape |
| --- | --- |
| `categories.json` | `[{ "slug", "label", "description"?, "image"? }]` |
| `products.json` | `[{ "slug", "model", "category", "price", "specs", "image", "tags"?, "createdAt", "onOffer"?, "offerPrice"? }]` |
| `filters.json` | `{ "brand"?: [slug], "cpu"?: [slug], "gpuSeries"?: [slug], "ram"?: [slug], "storage"?: [slug] }` |

```json
{
  "slug": "example-slug",
  "model": "Example model",
  "category": "equipos",
  "price": { "amount": 0, "currency": "USD" },
  "specs": ["first spec"],
  "image": { "url": "/media/example.webp", "alt": "Example", "width": 800, "height": 600 },
  "tags": { "brand": "asus", "cpu": "amd", "gpuSeries": "50", "ram": "16", "storage": ["1tb"] },
  "createdAt": "2026-12-01T00:00:00Z",
  "onOffer": true,
  "offerPrice": { "amount": 0, "currency": "USD" }
}
```

Rules are enforced by the generated schema when the catalogue loads; a rule break
stops the process instead of serving broken data. The error names the file, the
record and the field:

```text
loading catalogue: products.json: products[0] (lg): at '/price/currency': 'usd' does not match pattern '^[A-Z]{3}$'
```

- `slug` is lowercase words joined by dashes and unique per file.
- Every product's `category` must exist in `categories.json`.
- `price.currency` is an uppercase ISO 4217 code; `amount` is non-negative and
  expressed in major units (`1450` means `1450 USD`).
- `specs` has at least one non-blank entry; `image.url` and `image.alt` are
  required and non-blank; `width`/`height` are optional.
- `createdAt` is a required RFC 3339 timestamp; `onOffer` and `offerPrice` are
  optional, and the offer filter only reads the flag.
- `tags` is optional and never rendered by the storefront: it exists so a client
  can filter without parsing `specs`. Every tag value is a slug declared in
  `filters.json`, and `tags.storage` has at least one entry when present.
- Unknown fields are rejected, so a typo surfaces immediately.

A missing file or directory logs a warning and serves an empty collection: the
API runs before any catalogue exists.

### The filter vocabulary

`filters.json` is the list of values each tag facet accepts. It lives in data, not
in code, because the user creates the tags in the Studio: a new brand or a new GPU
series is an edit there (or in `filters.json` in the JSON mode), never a deploy.
The only part in code is the set of facets themselves (`brand`, `cpu`,
`gpuSeries`, `ram`, `storage`).

The JSON Schema checks the shape of a tag (a lowercase slug) and the loader checks
membership, exactly like a product pointing at a declared category. When the file
is absent the vocabulary is empty and tag values are only shape-checked, so a
fresh clone still serves; when a facet is absent it does not constrain anything.

```json
{
  "brand": ["asus", "hp", "lenovo"],
  "cpu": ["intel", "amd"],
  "gpuSeries": ["20", "30", "40", "50"],
  "ram": ["8", "16", "32", "64"],
  "storage": ["256gb", "512gb", "1tb", "over-1tb"]
}
```

`storage` uses `over-1tb` for anything above 1 TB, so `2TB` is `over-1tb` and not
`1tb`.

## Commands (from the repository root)

```bash
pnpm api          # go run ./cmd/api, listening on :8080
pnpm api:test     # go test ./...
pnpm api:build    # builds apps/api/bin/api
pnpm gen          # regenerate the JSON Schema and the zod contract
pnpm gen:check    # fail if either generated artifact is stale
pnpm contracts:check   # validates the running API against the zod schemas
```

## Environment

| Variable | Default | Purpose |
| --- | --- | --- |
| `PCL_API_ADDR` | `:8080` | listen address; when empty, `:PORT` is used |
| `PORT` | unset | port a hosting platform injects (Render, Heroku); the server binds `:PORT` |
| `PCL_API_CATALOGUE_SOURCE` | `sanity` | `sanity` reads the CMS, `json` reads the files |
| `PCL_API_DATA_DIR` | `./data` | directory the JSON adapter reads |
| `PCL_SANITY_PROJECT_ID` | `8egd5wh9` | Sanity project |
| `PCL_SANITY_DATASET` | `production` | dataset the API reads |
| `PCL_SANITY_API_VERSION` | `2024-10-01` | Content Lake API version |
| `PCL_SANITY_TOKEN` | empty | optional bearer token for a private dataset |
| `PCL_SANITY_CACHE_TTL` | `60s` | how long one answer is reused |
| `PCL_REVALIDATE_SECRET` | empty | bearer secret for `POST /internal/cache/flush`; empty disables the route |
| `PCL_API_CORS_ORIGINS` | `http://localhost:4321` | comma-separated allowed origins |
| `PCL_SUPABASE_URL` | empty | Supabase project URL; empty disables auth |
| `PCL_SUPABASE_ANON_KEY` | empty | Supabase anon key; empty disables auth |
| `PCL_SUPABASE_JWT_SECRET` | empty | optional HS256 secret for local token verification |
| `PCL_SUPABASE_JWT_AUD` | `authenticated` | expected JWT audience |
| `PCL_AUTH_COOKIE_NAME` | `pcl_session` | session cookie name |
| `PCL_AUTH_COOKIE_SECURE` | `false` | set `true` behind HTTPS |

`godotenv` loads `./.env` at startup when the file exists. Because `pnpm api`
runs the command from `apps/api`, that file is `apps/api/.env`. Variables
already exported in the process take precedence, and a missing `.env` is not an
error. Keep real secrets out of git; `.env` is ignored.

When `PCL_SUPABASE_JWT_SECRET` is empty, or the local HS256 signature does not
match, `/auth/me` asks Supabase Auth to validate the token. That fallback also
covers projects using asymmetric signing keys.

## Not in this phase

- No catalogue data is committed; the files are created when the real content
  arrives.
- The storefront reads the catalogue from this API and authenticates against it.
  The catalogue itself is authored in Sanity, not here.
- The API has no write routes. Admin authentication belongs to the CMS; Supabase
  auth only protects account pages and payment.
- No purchase logic: the cart stays in `localStorage` and checkout is still a
  placeholder.
- No pagination.
