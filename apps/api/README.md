# API (Go) — phase 1

REST API over JSON files. The data source sits behind a port, so moving to
Supabase or a CMS later replaces one adapter and leaves the HTTP layer, the
contracts and the front-end untouched.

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
│   │   └── jsonstore/    # adapter: loads data/*.json and writes changes back
│   └── httpapi/          # routes, envelopes, CORS, request log, panic recovery
└── data/                 # JSON files (not committed yet)
```

Only `internal/store/jsonstore` knows the catalogue lives in files. `cmd/api/main.go`
is the single place that chooses an implementation — that is the seam for the
database or CMS migration.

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
- `product.schema.json` describes the stored product and
  `product-input.schema.json` the `POST` body: the same document minus the fields
  the server stamps (`createdAt`). `product-update.schema.json` and
  `category-update.schema.json` describe the `PATCH` bodies: the editable subset,
  all optional, with `minProperties: 1` so an empty patch is rejected. A test
  compares the field sets, so adding a field to one struct and forgetting another
  fails the build instead of drifting.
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
| `POST` | `/api/v1/products` (body below) | `201`, `{ "data": Product }` + `Location` |
| `GET` | `/api/v1/products/{slug}` | `{ "data": Product }` |
| `PATCH` | `/api/v1/products/{slug}` (body below) | `200`, `{ "data": Product }` |
| `DELETE` | `/api/v1/products/{slug}` | `204`, no body |
| `GET` | `/api/v1/categories` | `{ "data": [Category], "meta": { "count": n } }` |
| `POST` | `/api/v1/categories` (body below) | `201`, `{ "data": Category }` + `Location` |
| `GET` | `/api/v1/categories/{slug}` | `{ "data": Category }` |
| `PATCH` | `/api/v1/categories/{slug}` (body below) | `200`, `{ "data": Category }` |
| `DELETE` | `/api/v1/categories/{slug}` | `204`, no body; `409` while products point at it |
| `POST` | `/api/v1/auth/login` (body below) | `200`, `{ "data": User }` + `Set-Cookie` |
| `GET` | `/api/v1/auth/me` | `200`, `{ "data": User }` |
| `POST` | `/api/v1/auth/logout` | `204`, clears the session cookie |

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
`conflict`, `payload_too_large`, `unsupported_media_type` and `internal`. Unknown
routes and wrong methods answer JSON too — nothing falls back to plain text.

## Creating records

`POST /api/v1/products` and `POST /api/v1/categories` store one record and answer
`201` with the resource as a later `GET` would return it, plus a `Location` header
with its new URL.

- `Content-Type: application/json` is required (`415 unsupported_media_type`
  otherwise) and the body is capped at 1 MiB (`413 payload_too_large`).
- The product body is the resource without the fields the server owns:
  `createdAt` (stamped from the server clock, which is what makes `?new=true`
  honest for created records) and the image dimensions (`width` and `height`).
  Sending any of them is a `400 invalid_body`, not a field that gets ignored.
  The stored image keeps `width`/`height` as optional positive pixel counts:
  omitted or `null` means "unknown" and the client sizes the box, while `0`,
  `-0` and negative numbers are rejected.
- The category body is the resource itself:
  `{ "slug", "label", "description"?, "image"? }`. `image` is
  optional and uses the same `url`/`alt` shape as a product image; it is what the
  home tiles render, and the CMS is what guarantees a published category has one.
- The same schema that guards the files validates the body, and the catalogue
  rules then run against the stored data: the category must exist and every tag
  must be declared in `filters.json`, otherwise `400 invalid_body`.
- `slug` is required and unique: a duplicate answers `409 conflict` with `the
  resource already exists`, and the server never invents suffixes. The message
  names neither the field nor the taken value; both are logged on the server.
- An `invalid_body` message is deliberately terse: it says which contract the body
  did not match and nothing else. The schema knows the missing fields, the patterns
  and the properties it rejects; echoing that back would hand a client a map of the
  validation, so the detail is logged on the server instead. The same goes for the
  catalogue rules: the message names the offending value, never the vocabulary
  behind it.

```bash
curl -i -X POST http://localhost:8080/api/v1/products \
  -H 'Content-Type: application/json' \
  -d '{
    "slug": "monitor-27",
    "model": "Monitor 27",
    "category": "monitores",
    "price": { "amount": 220, "currency": "USD" },
    "specs": ["27 pulgadas", "144Hz"],
    "image": { "url": "/media/monitores/monitor-27.webp", "alt": "Monitor 27" },
    "tags": { "brand": "lg" }
  }'
```

> **No authentication yet.** The write endpoints are open on purpose for this
> phase: do not expose the port outside a trusted machine until auth lands with
> the CMS. `POST`, `PATCH` and `DELETE` are the write verbs; `PUT` answers
> `405`.

The JSON adapter rewrites `products.json` or `categories.json` atomically — a
temporary file in the same directory, flushed and renamed over the original —
and only then updates memory. A crash mid-write keeps the previous file, and a
failed write leaves the catalogue as it was.

## Updating records

`PATCH /api/v1/products/{slug}` and `PATCH /api/v1/categories/{slug}` edit one
record and answer `200` with the resource as a later `GET` would return it. PATCH
is partial: only the keys present in the body change, and every absent key keeps
its stored value.

- The product accepts `model`, `category`, `price.amount`, `specs`, `image`
  (`url` and `alt`), `tags`, `onOffer` and `offerPrice`. The server-owned fields
  are not editable: `slug` identifies the resource in the path, `price.currency`
  is fixed at creation, `createdAt` is the server clock and the image dimensions
  (`width`/`height`) come from the media step. Sending any of them is a
  `400 invalid_body`, exactly like `POST`.
- The category accepts `label`, `description` and `image` (`url` and `alt`).
  `slug` is not editable and sending it is a `400 invalid_body`.
- A `price` object in the body must carry `amount`; the stored `currency` never
  changes. To clear an optional value, send `null`: `tags: null` and
  `offerPrice: null` on a product, `image: null` on a category, and
  `description: ""` clears the text. Replacing a product image keeps
  `width`/`height` only when the `url` is unchanged; a new `url` resets them
  because the old dimensions described another image.
- An empty body (`{}`, or no bytes at all) is a `400 invalid_body`: a PATCH that
  changes nothing is a mistake, not a silent no-op. `Content-Type` and the 1 MiB
  cap work as in `POST` (`415 unsupported_media_type`, `413 payload_too_large`).
  The zod contract cannot express the schema's `minProperties: 1`, so
  `updateProductSchema`/`updateCategorySchema` accept `{}`; the API still rejects
  it.
- After applying the change the resulting record is validated against the schema
  and the catalogue rules (the category must exist, the tags must be declared),
  so a change that would leave a broken record is rejected with
  `400 invalid_body`. A slug that does not exist is a `404 not_found` naming the
  requested slug.

```bash
curl -i -X PATCH http://localhost:8080/api/v1/products/monitor-27 \
  -H 'Content-Type: application/json' \
  -d '{ "price": { "amount": 199 }, "onOffer": true }'
```

The merge happens inside the JSON adapter under its mutex, so two concurrent
PATCH requests serialize and neither overwrites the other; the file is rewritten
atomically before memory changes, as with every write.

## Deleting records

`DELETE /api/v1/products/{slug}` and `DELETE /api/v1/categories/{slug}` remove one
record and answer `204` with no body. A slug that does not exist is a `404
not_found`, so a repeated delete tells the client the record was already gone
instead of pretending it removed something.

A category a product still points at is a `409 conflict` with `the resource is
still in use`. Removing it would leave `products.json` referencing a category that
no longer exists, and the loader rejects that catalogue on the next start, so the
client has to delete or move those products first. The reason (which category,
how many products) is logged on the server, never returned.

```bash
curl -i -X DELETE http://localhost:8080/api/v1/products/monitor-27
```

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

The Astro client reads `PUBLIC_API_BASE_URL` at build time; its default is
`http://localhost:8080`. The account pages and the payment action validate the
session against `/api/v1/auth/me`. Catalogue write endpoints remain open because
the CMS owns administrative authentication.

## Data files

`PCL_API_DATA_DIR` (default `./data`, relative to the process directory).
Three optional files: `categories.json`, `products.json` and `filters.json`. The
API rewrites `products.json` and `categories.json` when a record is created,
updated or deleted; `filters.json` is only read, because its values are the
vocabulary the write path validates against.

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
in code, because the user creates the tags in the CMS: a new brand or a new GPU
series is an edit to this file, never a deploy. The only part in code is the set of
facets themselves (`brand`, `cpu`, `gpuSeries`, `ram`, `storage`).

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
| `PCL_API_ADDR` | `:8080` | listen address |
| `PCL_API_DATA_DIR` | `./data` | directory the JSON adapter reads |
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
- The storefront only calls the API for authentication; catalogue pages still
  read their local data.
- Catalogue write endpoints remain open; the CMS owns administrative
  authentication. Supabase auth only protects account pages and payment.
- No purchase logic: the cart stays in `localStorage` and checkout is still a
  placeholder.
- No `PUT`: records are created, read, edited with `PATCH` and deleted. `DELETE`
  of a category still referenced by a product answers `409`; delete or move its
  products first.
- No pagination.
