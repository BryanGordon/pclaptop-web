# Catálogo — actualización por PATCH

Rama `feat/backend-api`. Runner: `go -C apps/api test ./...`. Verificación funcional: `pnpm gen:check`, `pnpm contracts:typecheck` y servidor real con `pnpm contracts:check`. **Sin commits hasta que el usuario lo pida** (preferencia explícita, ver `## Log` L1).

## Specs

- **S1** — «Vamos ahora con los PATCH, vamos usar esos en vez del PUT»: `PATCH /api/v1/products/{slug}` y `PATCH /api/v1/categories/{slug}` actualizan el recurso y responden `200` con `{ "data": Product }` / `{ "data": Category }`. `PUT` sigue respondiendo `405`; el `Allow` de los recursos individuales pasa a `GET, PATCH, DELETE`.
- **S2** — «los campos modificables para products son todos excepto el slug y la currency del price»: el cuerpo admite `model`, `category`, `price.amount`, `specs`, `image` (`url` y `alt`), `tags`, `onOffer` y `offerPrice`. `slug` (identifica el recurso en la ruta), `price.currency`, `createdAt` y `image.width`/`height` no son modificables y enviarlos es `400 invalid_body` (campo desconocido), igual que en `POST`.
- **S3** — «En las categories se cambia todo menos el slug»: el cuerpo admite `label`, `description` e `image` (`url` y `alt`). `slug` no es modificable y enviarlo es `400 invalid_body`.
- **S4** — PATCH es parcial: solo cambian las claves presentes en el cuerpo; las ausentes conservan su valor. `price` presente exige `amount` (la `currency` almacenada no cambia). Un cuerpo `{}` (sin cambios) es `400 invalid_body`; un cuerpo vacío de bytes conserva el `400` existente.
- **S5** — Limpiar opcionales: `tags: null` deja el producto sin tags; `offerPrice: null` lo deja sin precio de oferta; `image: null` en una categoría la deja sin imagen; `description: ""` borra la descripción. En el producto, reemplazar `image` conserva `width`/`height` solo si la `url` no cambia (si cambia, se reinician porque describían otra imagen).
- **S6** — Reglas del catálogo: tras aplicar el cambio, el producto resultante se valida contra el schema y contra el catálogo (la categoría debe existir y las tags deben estar declaradas). Un fallo es `400 invalid_body` con el mensaje de la regla, sin vocabulario ni detalle de validación. Un `slug` inexistente es `404 not_found` nombrando el slug pedido.
- **S7** — Persistencia y concurrencia: el adaptador aplica el cambio bajo el mutex, reescribe el fichero con la escritura atómica existente y solo entonces cambia el snapshot. La fusión se hace en el store para que dos PATCH concurrentes no se pisen. Un fallo de escritura deja memoria y disco como estaban.
- **S8** — Contrato: se generan `product-update.schema.json` y `category-update.schema.json` desde los structs, el zod publica `updateProductSchema`/`updateCategorySchema` y `pnpm gen:check` falla si se olvidan.
- **S9** — CORS anuncia `PATCH`; `PATCH` rechaza query string con `400 invalid_query`; `Content-Type` no JSON es `415` y un cuerpo por encima del límite `413`.
- **S10** — Supuesto: `createdAt` sigue siendo del servidor y `image.width`/`height` siguen siendo del paso de media, porque las decisiones previas (S5 y S10 de `catalogue-writes.md`) existen para que el filtro `new` sea honesto y para que el cliente no distorsione el storefront. No se reabren en este feature.

## Tasks

| ID | Task | Specs | Route | Status |
| --- | --- | --- | --- | --- |
| T1 | `catalog`: `UpdateProduct`, `PriceUpdate`, `UpdateCategory` + `ApplyTo` | S2–S5, S10 | inline | hecho |
| T2 | `schemagen` + `catalogschema`: schemas de actualización, `minProperties: 1`, nullables | S2–S5, S8 | inline | hecho |
| T3 | `store`: `UpdateProduct`/`UpdateCategory` en el puerto y en `jsonstore` | S6, S7 | inline | hecho |
| T4 | `httpapi`: handlers PATCH, mapeo de errores, rutas y CORS | S1, S6, S9 | inline | hecho |
| T5 | Tests de transporte, store y dominio | S1–S9 | inline | hecho |
| T6 | Contrato zod: schemas de actualización y sondas en `check-api.ts` | S8 | inline | hecho |
| T7 | Documentación (`apps/api/README.md`) | S1–S9 | inline | hecho |

## Log

- **L1** — Petición (user, verbatim, 2026-12-04): «Vamos ahora con los PATCH, vamos usar esos en vez del PUT, los campos modificables para products son todos excepto el slug y la currency del price. En las categories se cambia todo menos el slug.»
- **L2** — Restricción vigente (memoria, 2026-12-03): el usuario exige que NO se hagan commits sin su permiso explícito. Este feature no commitea.
- **L3** — Diseño (2026-12-04). El cuerpo de actualización es un struct propio con punteros (`catalog.UpdateProduct`, `catalog.UpdateCategory`): el puntero distingue «ausente» de «valor cero», que es lo que hace real el PATCH parcial y permite `onOffer: false`. `price` usa `PriceUpdate` con solo `amount`; `image` reutiliza `NewImage` (url/alt) para que las dimensiones sigan siendo del servidor. Las claves anulables (`tags`, `offerPrice`, `image` de categoría) se marcan `nullable` y `schemagen.nullableAsAnyOf` las publica como `anyOf` tipado. El schema lleva `minProperties: 1` para que `{}` no sea un no-op silencioso.
- **L4** — Fusión (2026-12-04). `ApplyTo` vive en el dominio y es puro; el store lo aplica bajo el mutex y valida el resultado antes de escribir, así dos PATCH concurrentes se serializan y ninguno pisa al otro. La `currency` de `price` no se toca nunca. Si cambia `image.url` se reinician `width`/`height`; si solo cambia `alt`, se conservan.
- **L5** — Verificación (2026-12-04). `go test ./...`, `go vet ./...`, `gofmt -l`, `pnpm gen:check`, `pnpm contracts:typecheck` limpios. Verificación funcional con servidor real y `pnpm contracts:check`.
- **L6** — Verificación funcional final (2026-12-04). Servidor real sobre una copia del catálogo en un directorio temporal (nunca el `apps/api/data` real). `pnpm contracts:check` satisfecho (17 comprobaciones). Sondas manuales: PATCH de producto 200 con `price.amount`+`onOffer` conservando el resto; `slug` inmutable 400; slug inexistente 404 nombrando el slug; `{}` 400; sin `Content-Type` 415; `PUT` 405 con `Allow: GET, PATCH, DELETE`; imagen con misma `url` conserva `width`/`height`, con `url` nueva los reinicia; `tags: null`/`offerPrice: null` limpian; categoría `description: ""` + `image: null` limpian; categoría inexistente 400; tag no declarada 400; query string en PATCH 400 `invalid_query`; CORS preflight anuncia `PATCH`. `apps/api/README.md` actualizado (tabla de endpoints, sección «Updating records», verbos de escritura, «Not in this phase»). Sin commits.
