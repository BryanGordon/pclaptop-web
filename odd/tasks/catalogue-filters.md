# Catálogo — tags y filtros de la API

Rama `feat/backend-api`. Runner: `go -C apps/api test ./...` (Go 1.27.3) y `pnpm --filter @pclaptop/contracts typecheck`. Verificación funcional: `pnpm api` + `pnpm contracts:check` + `pnpm gen:check`.

## Specs

- **S1** — «Quiero usar los filtros como tags, estas tags no se van mostrar en el front, solo va a ser de uso para la API. Un mismo producto puede constar con mas de una tag»: `Product` gana `tags` con las facetas `brand`, `cpu`, `gpuSeries`, `ram` (string cada una) y `storage` (array, un producto puede tener varios discos). Todas opcionales: un monitor no tiene CPU ni RAM.
- **S2** — «las tags las va a crear el usuario en el CMS» y «¿puede existir la posiblidad de que el usuario modifique esos datos en el CMS sin tocar codigo?»: los valores válidos de cada faceta se declaran en datos (`filters.json`), no en un enum de Go. Añadir una marca o una serie nueva no requiere tocar código ni regenerar contratos. El código solo fija los nombres de las cinco facetas.
- **S3** — Filtros como query params sobre `/products`: `category` (existente), las cinco facetas (repetibles: OR dentro de la faceta) y `priceMin`/`priceMax`. AND entre facetas distintas. Desconocido, vacío, repetido en param único, valor fuera del vocabulario o número inválido → 400 `invalid_query`; valor declarado sin coincidencias → 200 con lista vacía.
- **S4** — «Flag onOffer + precio»: `onOffer` boolean y `offerPrice` opcional. `?offer=true|false` filtra solo por el flag, sin comparar precios.
- **S5** — «createdAt + ventana de 30 días»: `createdAt` obligatorio (RFC 3339). `?new=true` = creados en los últimos 30 días; `false` = más antiguos.
- **S6** — «Siempre price»: `priceMin`/`priceMax` comparan `price.amount` (unidades mayores, USD), nunca `offerPrice`. Llegan desde un input del front.
- **S7** — Los sorts quedan fuera: no se añade `sort` ni `order` en esta fase.
- **S8** — Schema JSON y `generated.ts` regenerados; README de la API con `filters.json` y el contrato de query.
- **S9** — Catálogo local actualizado (tags, `createdAt`, ofertas) y `filters.json` creado; los JSON siguen ignorados por git (S5 del documento anterior).

## Tasks

| ID | Task | Specs | Route | Commit |
| --- | --- | --- | --- | --- |
| T1 | `catalog`: `Tags`, `CreatedAt`, `OnOffer`, `OfferPrice` + `FilterVocabulary` y reglas de vocabulario | S1, S2, S4, S5 | inline | `c5532a1` |
| T2 | `schemagen`: `tags.storage` con patrón y `minItems`; regenerar schema + zod | S1, S8 | inline | `c5532a1` |
| T3 | `store.ProductFilter` + `Store.Vocabulary` | S3 | inline | `c5532a1` |
| T4 | `jsonstore`: `filters.json`, validación de tags, filtrado por facetas/precio/oferta/nuevedad | S2, S3, S4, S5 | inline | `c5532a1` |
| T5 | `httpapi`: parser de query con el contrato nuevo (`checkQuery` solo para categorías) | S3–S6 | inline | segundo commit |
| T6 | Datos locales: tags, `createdAt`, `onOffer`, `filters.json` | S9 | inline | no versionados |
| T7 | Documentación | S8 | inline | segundo commit |

## Log

- **L1** — Petición (user, verbatim, 2026-12-01): «Ok, te comento el valor para los rangos precios va ser a traves de un input en el front. Algo que no cai en cuenta es de las tarjetas AMD, pero si mal no recuerdo la forma de nombraslas era parecidas a las de envidia, eso lo investigare y lo añadimos despues. Se me olvidaba decirte que tengas en cuenta que las tags las va a crear el usuario en el CMS. Perfecto implementa los filtros con las ofertas y los productos nuevos, y con los rangos de precio, los sort los dejamos para despues.»

- **L2** — Decisiones del cliente (respuestas a las cuatro preguntas, 2026-12-01): tags «La primera opcion que me das es buena» + «¿puede existir la posiblidad de que el usuario modifique esos datos en el CMS sin tocar codigo?»; oferta «Flag onOffer + precio»; nuevo «createdAt + ventana de 30 días»; rango de precio «Siempre price».

- **L3** — Decisión (vocabulario en datos): `filters.json` declara `{ brand, cpu, gpuSeries, ram, storage }`. El schema valida forma (patrón de slug) y el load valida pertenencia al vocabulario, que es una regla entre documentos como la de `category`. Una faceta sin valores declarados no restringe (fichero ausente = API arranca y no detecta typos de valor). Las series AMD quedan fuera hasta que el cliente las investigue (L1).

- **L4** — Implementación T1–T2 (2026-12-01): `Tags`/`CreatedAt`/`OnOffer`/`OfferPrice` en `catalog.Product`; `FilterVocabulary` con `Declares`/`Validate`; `ValidateProducts` recibe el vocabulario y valida pertenencia; `schemagen` parchea `tags.storage` (`items` no vacío, `minItems: 1`). Dos reglas viven en `Product.Validate` antes del schema porque el round-trip struct→JSON las pierde: `createdAt` cero y `storage` explícitamente vacío. El compilador de schema activa `AssertFormat()`, así una fecha que no parsea se rechaza también en validación de documento.

- **L5** — Implementación T3–T5: `store.ProductFilter` con facetas, `Offer`, `CreatedAfter`/`CreatedBefore`, `PriceMin`/`PriceMax` (AND entre campos, OR dentro de un slice); `Store.Vocabulary`. `jsonstore` carga `filters.json` (ausente = vocabulario vacío), valida el vocabulario y filtra. `httpapi/query.go` parsea y valida; el handler pide el vocabulario al store y devuelve 400 `invalid_query` para un valor no declarado. `Config.Now` inyecta el reloj del filtro `new` (ventana de 30 días) para que el store siga sin reloj.

- **L6** — Implementación T6: 16 productos con `tags`, `createdAt: 2026-12-01T00:00:00Z` (fecha de alta en la API, provisional) y `onOffer: true` en `asus-tuf-a15`, `asus-v16` y `asus-rog-strix-g16` (los de `offers.ts`). Sin `offerPrice` porque el front no tiene precio de oferta: el CMS lo rellenará. `filters.json` creado con las 9 marcas actuales, cpu intel/amd, series 20–50, ram 8/16/32/64 y storage 256gb/512gb/1tb/over-1tb. El `8GB GDDR7` de la RTX es VRAM, no `storage`.

- **L7** — Verificación (2026-12-01): `go test ./...` verde (catalog, catalogschema, schemagen, httpapi, jsonstore), `go vet` limpio, `gofmt -l` limpio, `pnpm gen:check` y `contracts:typecheck` limpios, servidor real en `:8099` con `pnpm contracts:check` → «Contract satisfied» (16 productos, 5 categorías). Sondas en vivo: `?offer=true` → 3; `?new=true` → 16; `?brand=asus&ram=16&storage=1tb` → 2; `?priceMin=300&priceMax=400` → 3; `?brand=assus` → 400 «is not a declared value»; `?priceMin=9&priceMax=1` → 400; `?sort=price` → 400 unknown.

- **L8** — Entrega (2026-12-03): renombrado `validateVocabulary` a `rejectUndeclaredValues` (el nombre anterior parecía validar el vocabulario, que es `FilterVocabulary.Validate`). Commits en `feat/backend-api`: `c5532a1` lleva T1–T4 (modelo, schema, contrato y store) y `cbe1374` lleva T5–T7 (transporte, documentación y este documento). Los datos locales siguen fuera de git.

- **L9** — Hallazgo y arreglo (2026-12-03): en un clon limpio de Windows con `core.autocrlf=true` los `*.schema.json` se escriben con CRLF, el generador emite LF y `TestGeneratedSchemasAreUpToDate` falla; reproducido también en `84c8a65`, así que no venía de esta feature. Añadido `.gitattributes` con `* text=auto eol=lf` para que el checkout sea idéntico en todas las plataformas. Verificado en un worktree limpio (`w/lf` en los dos artefactos generados y suite completa en verde).
