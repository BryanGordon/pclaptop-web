# @pclaptop/contracts

The wire contract of the PC Laptop API, written with zod. Every response shape
the API can produce has a schema here, and the front-end parses responses with
these schemas instead of trusting `fetch`.

The catalogue schemas are generated from the Go structs, so the server and every
client enforce exactly the same rules. The envelopes are hand-written because they
carry invariants JSON Schema cannot express (`meta.count === data.length`).

This package is the part of the data layer that survives the move from JSON
files to Supabase or a CMS: the transport behind the API is replaced, the wire
shape stays, so these schemas and their callers keep working.

## Where the schemas come from

```text
apps/api/internal/catalog/*.go                  structs + jsonschema tags
        │  pnpm gen  (go run ./cmd/gen-schema)
        ▼
apps/api/internal/catalogschema/*.schema.json   JSON Schema Draft 2020-12
        │  scripts/gen-contracts.ts  (deref + json-schema-to-zod)
        ▼
src/generated.ts                                productSchema, categorySchema, Product, Category
```

`src/generated.ts` is committed and must not be edited by hand: change the Go
struct or its tags, then run `pnpm gen`. `pnpm gen:check` — and the `schemagen` Go
test — fail when either artifact is stale.

## What it exports

| Export | Shape |
| --- | --- |
| `productSchema`, `categorySchema` | catalogue items, generated from the Go structs |
| `Product`, `Category` | types inferred from those schemas |
| `productListSchema`, `productItemSchema` | endpoint responses |
| `categoryListSchema`, `categoryItemSchema` | endpoint responses |
| `healthResponseSchema`, `errorEnvelopeSchema` | probe and failure envelope |
| `parseContract(schema, value, label?)` | parses or throws `ContractError` |
| `formatIssues(error)` | `path: message` lines for logs |

`Price` and `Image` are inlined by the generator (JSON Schema `$ref` is resolved
before code generation), so there are no `priceSchema`/`imageSchema`/`slugSchema`
exports. If a client needs one of them alone, take it from the parent:
`productSchema.shape.price`, `productSchema.shape.image`.

## Usage

```ts
import { parseContract, productListSchema } from '@pclaptop/contracts'

const response = await fetch('http://localhost:8080/api/v1/products')
const { data, meta } = parseContract(productListSchema, await response.json(), 'GET /products')
```

A shape mismatch throws `ContractError` with the offending field, which is far
cheaper to debug than an `undefined` leaking into a component.

## Checks

```bash
pnpm --filter @pclaptop/contracts gen        # regenerate src/generated.ts
pnpm --filter @pclaptop/contracts gen:check  # fail if it is stale
pnpm --filter @pclaptop/contracts typecheck  # tsc --noEmit
pnpm --filter @pclaptop/contracts check      # needs a running API
```

The check parses every endpoint with the schemas above, plus two invariants:
`meta.count` matches the array length, and every product points at a declared
category. Point it at another host with `PCL_API_URL`.
