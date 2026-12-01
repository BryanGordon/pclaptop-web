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
│   ├── store/            # the port: Store interface, ErrNotFound, ProductFilter
│   │   └── jsonstore/    # adapter: reads data/*.json, strict decoding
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

- The two documents are JSON Schema Draft 2020-12. They are generated and
  committed, so the API build and the front-end build need no generator, and the
  front-end needs no Go toolchain.
- `catalog.Product.Validate()` and `Category.Validate()` marshal the record and
  validate it against the embedded schema, so the server and the contract cannot
  drift apart.
- Only the rules a schema cannot express stay in Go (`internal/catalog/validate.go`):
  unique slugs and every product pointing at a declared category.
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
| `GET` | `/api/v1/products?category=<slug>` | `{ "data": [Product], "meta": { "count": n } }` |
| `GET` | `/api/v1/products/{slug}` | `{ "data": Product }` |
| `GET` | `/api/v1/categories` | `{ "data": [Category], "meta": { "count": n } }` |
| `GET` | `/api/v1/categories/{slug}` | `{ "data": Category }` |

The query string is part of the contract, not decoration. `/api/v1/products`
accepts exactly one parameter, `category`, once, with a slug value: a typo
(`?categroy=…`) answers `400 invalid_query` instead of a `200` carrying the
whole catalogue. A well-formed slug that matches nothing is still a `200` with
`"count": 0`, because that is a valid filter with no results, not an error.
`/api/v1/categories` accepts no parameters at all; `/healthz` ignores its query
string so probes can add cache-busters. A trailing `?` with nothing after it is
the same URL as no query (RFC 3986), and clients disagree on whether they keep
it, so it answers normally instead of failing.

Every failure uses the same envelope: `{ "error": { "code", "message" } }`, with
codes `invalid_query`, `not_found`, `method_not_allowed` and `internal`. Unknown
routes and wrong methods answer JSON too — nothing falls back to plain text.

## Data files

`PCL_API_DATA_DIR` (default `./data`, relative to the process directory).
Two optional files: `categories.json` and `products.json`.

| File | Shape |
| --- | --- |
| `categories.json` | `[{ "slug", "label", "description"?, "image"?, "sortOrder"? }]` |
| `products.json` | `[{ "slug", "model", "category", "price", "specs", "image" }]` |

```json
{
  "slug": "example-slug",
  "model": "Example model",
  "category": "equipos",
  "price": { "amount": 0, "currency": "USD" },
  "specs": ["first spec"],
  "image": { "url": "/media/example.webp", "alt": "Example", "width": 800, "height": 600 }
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
- Unknown fields are rejected, so a typo surfaces immediately.

A missing file or directory logs a warning and serves an empty collection: the
API runs before any catalogue exists.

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

## Not in this phase

- No catalogue data is committed; the files are created when the real content
  arrives.
- The front-end does not call the API yet.
- No authentication, pagination or write endpoints.
