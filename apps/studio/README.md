# PC Laptop CMS

Sanity Studio for the PC Laptop catalogue. It is the editorial source for products, categories and the filter vocabulary that the storefront will read once the Go API is connected to Sanity.

## Project

| Setting | Value |
| --- | --- |
| Project ID | `8egd5wh9` |
| Dataset | `production` |
| Studio path | `apps/studio` |

The project is account-owned. The Studio needs a Sanity login; the project ID and dataset are not secrets.

## Commands

Run from the repository root:

```bash
pnpm install
pnpm studio                 # start the Studio in development
pnpm studio:build           # production build
pnpm studio:typecheck       # tsc --noEmit
```

Or filter the workspace package directly:

```bash
pnpm --filter @pclaptop/studio dev
pnpm --filter @pclaptop/studio build
pnpm --filter @pclaptop/studio typecheck
pnpm --filter @pclaptop/studio lint
```

## Content model

### Product

| Field | Type | Notes |
| --- | --- | --- |
| `model` | string | Display name, required. |
| `slug` | slug | Generated from `model`, required. |
| `category` | reference | Points to a `category` document, required. |
| `price` | `price` object | `amount` and ISO 4217 `currency`. |
| `specs` | string[] | At least one entry. |
| `image` | `imageWithAlt` | Sanity image asset plus required alt text. |
| `tags` | `productTags` | Optional facets: brand, cpu, gpuSeries, ram, storage. |
| `createdAt` | datetime | Defaults to now; feeds the "new" filter. |
| `onOffer` | boolean | Editorial offer flag. |
| `offerPrice` | `price` object | Required from the Studio when `onOffer` is true. |

### Category

| Field | Type | Notes |
| --- | --- | --- |
| `label` | string | Display name, required. |
| `slug` | slug | Generated from `label`, required. |
| `description` | text | Optional. |
| `image` | `imageWithAlt` | Optional home tile image. |

### Filter vocabulary

A singleton document with the accepted values for `brand`, `cpu`, `gpuSeries`, `ram` and `storage`. New values are added in the Studio; no code change or deploy is required.

The product's `tags` field stores the slugs. The Studio validates their shape; the vocabulary is the editorial reference for the values the API will accept.

## Mapping to the Go API

The API contract uses a flat category slug and an image URL, while Sanity stores a reference and an image asset. The future Sanity adapter will need to:

- resolve `product.category` to `category.slug.current`;
- resolve `image` assets to a URL and, when available, width and height;
- keep the wire shape in `@pclaptop/contracts` unchanged.

`apps/api/data/*.json` remains the API source until that adapter exists.

## Checks

```bash
pnpm --filter @pclaptop/studio typecheck
pnpm --filter @pclaptop/studio build
```

The Studio build is separate from the Astro build; it is not part of the storefront deploy.
