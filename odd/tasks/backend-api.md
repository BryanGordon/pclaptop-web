# Backend API — fase 1 (JSON + Go + contratos zod)

Rama `feat/front-foundation`. Runner: `go -C apps/api test ./...` (Go 1.27.3) y `pnpm --filter @pclaptop/contracts typecheck` (Node 24). Verificación funcional: `pnpm api` + `pnpm contracts:check`.

## Specs

- **S1** — "empezar a usar datos a través de JSON, que se iran consumiendo a traves de la API de Go": la API Go sirve los datos desde ficheros JSON en disco.
- **S2** — "Crea la estructura necesaria para eso": esqueleto ejecutable y por capas (dominio, almacenamiento, transporte HTTP, configuración, entrypoint), con tests y documentación.
- **S3** — "Esto es una primera fase, ya que despues es probable que usemos una bdd con Supabase o saltemos a un CMS como strapi o algun otro, TEN MUY en cuenta esto para la arquitectura en un futuro cercano": el origen de datos vive detrás de un puerto (`store.Store`) con `context` y errores; cambiar a Supabase o a un CMS debe tocar solo el adaptador, nunca los handlers, el contrato ni el front.
- **S4** — "Usa zod desde el principio para validar datos": esquemas zod de cada recurso y de los sobres de respuesta, usados de verdad contra la API viva.
- **S5** — "Aun NO crees los JSON con la informacion hardcodeada, limitate a crear la api": no se versiona ningún JSON de catálogo; la API arranca y responde con colecciones vacías si no hay datos.
- **S6** — "TAMPOCO cambies todavia el front para hacer las peticiones a la API, primero vamos a revisar el codigo": cero cambios en `apps/web`.
- **S7** — "haz los cambios necesarios para implementar lo acordado respecto a C": los structs Go son la única fuente de verdad. Se genera JSON Schema (Draft 2020-12) desde sus tags y de ahí el zod; Go valida los datos contra ese mismo esquema al cargarlos. Solo quedan en Go las reglas que un esquema no expresa: slug único e integridad referencial. Artefactos generados y commiteados, con guardia de frescura local (sin CI).

## Tasks

| ID | Task | Specs | Route | Status | Evidence |
| --- | --- | --- | --- | --- | --- |
| T1 | Workspace: `packages/*` en pnpm, módulo Go `pclaptop/api`, árbol de capas | S2 | inline | done | `go.mod` + `go build` OK; `pnpm install --frozen-lockfile` OK |
| T2 | Dominio `catalog`: `Product`, `Category`, `Price`, `Image` + validación (slug, duplicados, categoría referenciada) | S1, S3 | inline | done | RED observado (undefined symbols) → GREEN `go test ./internal/catalog` 0.807s |
| T3 | Puerto `store.Store` (context + errores) y adaptador `jsonstore` con decodificación estricta | S1, S3 | inline | done | `go test ./internal/store/...` ok (9 casos: carga, filtro, 404, ficheros ausentes, campo desconocido, JSON roto, reglas, categoría no declarada, duplicados) |
| T4 | `httpapi`: rutas v1, sobres `{ data, meta }` / `{ error }`, CORS, recuperación de panic, log | S2 | inline | done | `go test ./internal/httpapi` ok (18 casos); smoke real con curl |
| T5 | `cmd/api`: configuración por entorno y apagado ordenado | S2 | inline | done | `go vet` limpio, binario arranca, `SIGTERM`/kill → "api stopped cleanly" en shutdown ordenado |
| T6 | `@pclaptop/contracts`: esquemas zod + script `check` contra la API viva | S4 | inline | done | `tsc --noEmit` limpio; `contracts:check` 8/8 ok contra API con fixtures temporales |
| T7 | Documentación: README raíz, README de la API (ficheros de datos y contrato), scripts raíz | S2, S5 | inline | done | README raíz + `apps/api/README.md` + `packages/contracts/README.md`; scripts `api`, `api:test`, `api:build`, `contracts:*` |
| T8 | Tags `jsonschema` en `catalog` + `internal/schemagen` + `cmd/gen-schema` → `internal/catalogschema/*.schema.json` | S7 | inline | done | `product.schema.json`/`category.schema.json` en Draft 2020-12, `additionalProperties:false`, `required` desde tags |
| T9 | `internal/catalogschema`: embed + compilación + `ValidateProduct`/`ValidateCategory` + tests de reglas de campo | S7 | inline | done | `schema_test.go` (16 casos de producto, 8 de categoría); error real `products[0] (lg): at '/price/currency': 'usd' does not match pattern '^[A-Z]{3}$'` |
| T10 | `catalog.Validate*` delega el campo en el esquema y conserva solo unicidad/referencias; `jsonstore` sin cambios | S7 | inline | done | `Product.Validate`/`Category.Validate` delegan; `validate.go` solo unicidad + referencia; `jsonstore_test.go` verde sin tocar el adaptador |
| T11 | `gen-contracts.ts` (deref + zod), `generated.ts` commiteado, retirada de `catalog.ts` | S7 | inline | done | `generated.ts` con `.strict()` en raíz/`price`/`image`; `catalog.ts` eliminado; `contracts:typecheck` limpio |
| T12 | Scripts `gen`/`gen:check`, guardia de frescura en `go test`, documentación | S7 | inline | done | `pnpm gen:check` verde en ambas mitades; `schemagen_test.go` compara en memoria; 3 README actualizados; `invopop` ausente de `go list -deps ./cmd/api` |

## Log

- **L1** — Backend fase 1 (user, verbatim, 2026-11-24): "Bien ahora vamos a empezar con el backend, considero que la pagina esta en condiciones para seguir trabajando en ella, se que aun quedan cosas por hacer como el tema de los iconos, mas informacion, etc.., pero eso te pasare pronto, iremos cambiando al front cuando haga falta. Por ahora para el backend vamos a empezar a usar datos a través de JSON, que se iran consumiendo a traves de la API de Go que previamente te dije. Crea la estructura necesaria para eso. Esto es una primera fase, ya que despues es probable que usemos una bdd con Supabase o saltemos a un CMS como strapi o algun otro, TEN MUY en cuenta esto para la arquitectura en un futuro cercano. Usa zod desde el principio para validar datos. Aun NO crees los JSON con la informacion hardcodeada, limitate a crear la api. TAMPOCO cambies todavia el front para hacer las peticiones a la API, primero vamos a revisar el codigo."

- **L2** — Decisión (zod): zod es TypeScript y no puede ejecutarse dentro de Go. La validación zod vive en `packages/contracts` (contrato de cable que usará el front y cualquier cliente) y Go valida en paralelo con las reglas del dominio (`internal/catalog`). `scripts/check-api.ts` parsea cada respuesta real con esos mismos esquemas, así zod trabaja desde el primer día sin tocar el front.

- **L3** — Decisión (arquitectura S3): `internal/store.Store` es el puerto (`ListProducts`, `GetProduct`, `ListCategories`, `GetCategory`, todas con `context` y `error`, más `ErrNotFound` y `ProductFilter`). `internal/store/jsonstore` es el único paquete que sabe que hay ficheros. Migrar a Supabase/Strapi = nuevo adaptador + una línea en `cmd/api/main.go`.

- **L4** — Decisión (contrato): sobres `{ data, meta: { count } }` para listas, `{ data }` para ítem, `{ error: { code, message } }` para fallos, `{ status: "ok" }` para `/healthz`. Rutas registradas por ruta y método comprobado en el handler para que también 405 y ruta desconocida respondan JSON. `price` es `{ amount, currency }` (ISO 4217) para que añadir una segunda moneda no rompa el contrato.

- **L5** — Evidencia (2026-11-24): `go vet ./...` limpio; `gofmt -l` sin salida; `go test ./...` catálogo + config + httpapi + jsonstore en verde. Smoke real con el binario: `/healthz` 200, `/api/v1/products` y `/api/v1/categories` 200 con `data: []` y `count: 0` sin ficheros de datos; 404/405 con sobre de error; preflight `OPTIONS` 204 con `Access-Control-Allow-Origin` configurado. `contracts:check` 8/8 contra API con fixtures en `%TEMP%` (categoría con imagen y `sortOrder`, producto con precio decimal e imagen opcional). No se creó ningún JSON de catálogo en el repo ni se tocó `apps/web`.

- **L6** — Entorno (bloqueante externo): `C:` está al 100% (5.8 MB libres). `pnpm api:build` falla al enlazar por falta de espacio en el temporal (`link.exe: resize output file failed`). Con `GOTMPDIR` en `D:` el build pasa, así que es disco, no código. Hay que liberar espacio en `C:` para que `pnpm api`, `pnpm api:build` y los builds de Astro funcionen sin variables extra.

- **L7** — Autorización (user, verbatim, 2026-11-27): "Perfecto entonces, haz los cambios necesarios para implementar lo acordado respecto a C."

- **L8** — Decisión (librerías, spike reproducible ×2): `invopop/jsonschema` v0.14.0 (structs + tags → Draft 2020-12) + `santhosh-tekuri/jsonschema/v6` v6.0.3 (valida documentos). Se descarta `kaptinlin/jsonschema` v0.9.10 pese a hacer ambos trabajos: su binario desplegable pesa 8.84 MB frente a 3.97 MB (2.2×, medido con `-s -w`), emite el objeto raíz duplicado dentro de `$defs` con un `$schema` anidado, no marca `additionalProperties: false` y sus errores de `$ref` anidados pierden el prefijo (`/currency` en vez de `/price/currency`). `i18n`, `uuid`, `testify` y `apd` no se compilan (verificado con `go list -deps`); lo que sí entra en `kaptinlin` es `goccy/go-yaml`, `x/net` y `x/text`. `invopop` solo se compila en `cmd/gen-schema`, nunca en el binario de la API.

- **L9** — Decisión (generación de zod): `json-schema-to-zod` 2.8.1 no resuelve `$ref` (su README lo indica), así que `gen-contracts.ts` dereferencia primero con `@apidevtools/json-schema-ref-parser`. Con deref, la salida de `invopop` conserva `.strict()` en raíz y en `price`; sin deref la de `invopop` degenera a `z.any()`.

- **L10** — Decisión (dónde valida Go): `catalog.Product.Validate()` y `Category.Validate()` pasan a delegar en el esquema embebido (`internal/catalogschema`), de modo que `jsonstore` no cambia: sigue decodificando estricto y llamando a `catalog.Validate*`. Los patrones de slug y moneda viven en los tags; se eliminan `slugPattern`, `currencyPattern` y los `validate` de `Image`/`Price` para no tener dos definiciones. La regla "cada spec no vacío" se aplica como parche tipado en `schemagen` porque el vocabulario de tags no expresa restricciones de ítem. Trampa de escaping: `pattern=\S` en el tag hace que `StructTag.Get` no pueda descomillar y descarte el tag completo (se pierde también `required`); hay que escribir `pattern=\\S` en el fuente. Los errores de validación se compactan quitando la cabecera del compilador y nombrando el recurso con un URN (`urn:pclaptop:schema:product`), para no filtrar rutas absolutas.

- **L11** — Cierre de T8–T12 (2026-11-27). Verificación observada:
  - `go -C apps/api test ./...` verde (catalog, catalogschema, config, httpapi, schemagen, jsonstore).
  - `go -C apps/api vet ./...` sin salida; `gofmt -l apps/api` limpio (se añadió el salto final que faltaba en `cmd/api/main.go` y `internal/httpapi/server.go`).
  - `go -C apps/api list -deps ./cmd/api` no contiene `invopop`: la reflexión solo se compila en `cmd/gen-schema`.
  - `pnpm gen:check` verde en ambas mitades ("schemas are up to date", "generated.ts is up to date").
  - `pnpm contracts:typecheck` limpio.
  - API real con fixtures temporales fuera del repo (2 productos, 2 categorías) en `:8095`: `pnpm contracts:check` 8/8, "Contract satisfied.".
  - Fixture inválido (`currency: "usd"`) aborta el arranque con `loading catalogue: products.json: products[0] (lg): at '/price/currency': 'usd' does not match pattern '^[A-Z]{3}$'`.
  - Fixtures y binarios temporales eliminados; sin restos en el repo ni en `D:/tmp`.
  - Nada commiteado: el árbol sigue sin commitear en `feat/front-foundation` por decisión del cliente.

- **L12** — Rama y commit (2026-11-27): el backend no va en `feat/front-foundation` (rama del front, 52 commits `(web)`); `main` solo tiene `.gitignore` y no sirve de base porque le falta el scaffold del workspace. Se creó `feat/backend-api` desde el HEAD del front (rama apilada) y se hizo un único commit `feat(api): add the Go catalogue API with generated schema contracts` (41 ficheros, +3125/−39). Sin push; cuando el front entre a `main`, rebase de `feat/backend-api` sobre `main` y el diff queda solo backend.

- **L13** — Normalización de CORS en un solo sitio (2026-11-27), pedido textual del cliente: «Ahora vamos a solucionar el problema de la normalizacion repetida que habiamos hablado antes. Se va quedar unicamente en la funcion WithCors. Ademas en esa funcion cambia el switch del segundo bloque de codigo por un if/else.»
  - `config.splitOrigins` ya no recorta cada entrada ni descarta las vacías: parte el valor tal cual (`strings.Split`). El guard de valor en blanco se mantiene solo para decidir el origen por defecto.
  - `withCORS` queda como único punto de normalización (`strings.TrimSpace` por entrada, descarte de vacías y `*`), y el segundo `switch` del handler pasó a `if allowAny { … } else if isAllowed { … }`.
  - `config_test` ahora fija que `splitOrigins` no normaliza; `httpapi_test` añade `TestCORSNormalizesConfiguredOrigins` con un origen configurado con espacios.
  - `go vet` y `go test ./...` verdes; `gofmt -l` limpio. Sin commitear.

- **L14** — Contrato de query en los listados (2026-11-30). El cliente probó la API con Yaak y reportó que `?` aceptaba cualquier cosa con 200; pidió validar antes de llegar a la consulta. Texto literal: «segun la tabla la "?" queda exlucida para que de un 200, es decir sin query. Desde la fila 2 hasta la 5 me parece correcto, la ultima tratala con un 400.»
  - Comportamiento nuevo: sin query → 200; `?` sola → 400; parámetro desconocido, repetido o vacío → 400; `category` que no cumple el patrón de slug → 400; slug válido sin coincidencias → 200 con lista vacía (punto aceptado por el cliente). `/api/v1/categories` no admite parámetros; `/healthz` sigue ignorando su query para no romper sondas.
  - Código de error nuevo `invalid_query` en el envelope existente.
  - El patrón de slug no se duplica: `catalogschema.MatchesSlug` lo lee del schema compilado (`$ref` → `$defs/Product.properties.slug.pattern`), que sale del tag del struct.
  - Ficheros: `httpapi/handlers.go` (`checkQuery`), `httpapi/respond.go`, `httpapi/httpapi_test.go`, `catalogschema/schema.go`, `catalogschema/schema_test.go`, `apps/api/README.md`. Se borran los dos comentarios sueltos del final de `httpapi/server.go` (notas del cliente) como acordó en L12.
  - Verificación: `go vet` y `go test ./...` verdes, `gofmt -l` limpio. Comprobado contra el servidor real en `:8097` con curl: `/products` 200, `/products?` 400, `?algo=algo` 400, `?category=algo` 200, `?category=` 400, `/categories?` 400. Binario y proceso temporales eliminados. Sin commitear.

- **L15** — Se retira la regla del `?` suelto (2026-11-30). El cliente confirmó en Yaak que el cliente descarta el `?` final al reconstruir la URL, así que esa regla dependía del cliente y no de la petición. Se elimina la comprobación de `ForceQuery`: `?` vacía responde igual que sin query (RFC 3986). El resto del contrato no cambia (desconocido, repetido, vacío o slug inválido → 400). Verificado en vivo en `:8097`: `/products?` y `/categories?` 200; `?algo=algo` 400; `?category=algo` 200; `?category=` 400. Tests actualizados con `TestQueryTreatsAnEmptyQueryAsNoQuery`; `go vet`, `go test ./...` y `gofmt -l` limpios.

- **L16** — Catálogo local para pruebas (2026-12-01). `apps/api/data/*.json` pasa a `.gitignore` (se mantiene `.gitkeep`): el catálogo es local y no se commitea, como pide S5.
  - Generados `products.json` (7 productos) y `categories.json` (5 categorías) desde `apps/web/src/data/products.ts` y `categories.ts` con un script temporal (typescript + sharp) que se borró al terminar.
  - `equipos` se añade a las categorías porque la API exige que la categoría de cada producto exista, y los 7 productos son de equipos. Los 4 tiles del front mantienen su orden con `sortOrder`.
  - `image.url` usa la ruta del alias `@media` (`/media/<carpeta>/<fichero>`); `width`/`height` se rellenan leyendo los ficheros con sharp. El cliente decidió mantener las dimensiones opcionales en el schema porque las decide el CMS, así que el contrato no cambia.
  - Verificado en vivo en `:8097`: arranque `catalogue loaded products=7 categories=5`; `/products` 7, `/categories` 5, `?category=equipos` 7, `?category=monitores` 0 (slug válido sin coincidencias), `/products/asus-tuf-a15` 200, `/products/nope` 404, `/categories/monitores` 200, `?categroy=x` 400.
  - Pendiente: precios y specs salen de `products.ts` y son provisionales (el propio fichero lo advierte). Sin commitear.

- **L17** — Sin imagen en `/categories` y revisión de `?category=` (2026-12-01). Texto literal del cliente: «En /categories devuelve el JSON con un campo de imagen, eso es totalmente innecesario, el front no consume ninguna imagen para las categorias. Luego hay un bug con /products?category=x, cualquier valor que coloque devuelve un objeto vacio, incluso cuando se usa con los valores que ya existen dentro del JSON de productos, por ejemplo componentes, impresoras, etc...»
  - `catalog.Category` pierde `Image *Image`: el campo desaparece del struct, del `category.schema.json` y de `categorySchema` en `packages/contracts/src/generated.ts` (regenerado con `pnpm gen`). `Image` sigue siendo obligatorio en `Product`; `product.schema.json` no cambia. `description` y `sortOrder` se mantienen.
  - Tests: se sustituyen los dos casos de imagen de `TestCategoryValidate` (Go y schema) por uno que fija el contrato nuevo (`image` ahora es campo desconocido y el load falla). RED observado antes del cambio (`expected an error mentioning "image", got nil`) y `TestGeneratedSchemasAreUpToDate` en rojo hasta regenerar.
  - `apps/api/data/categories.json` (local, ignorado) reescrito sin `image`: la decodificación es estricta y con el campo presente la API no arrancaría.
  - Documentación: fila de `categories.json` en `apps/api/README.md` sin `"image"?`.
  - `/products?category=` revisado en vivo y en código: el filtro funciona (`?category=equipos` devuelve los 7; salida de `/products` y de `?category=componentes` idéntica a la del binario previo al cambio). El vacío de `monitores`, `componentes`, `impresoras` y `repuestos` no es un bug del filtro: `products.json` solo contiene los 7 equipos de `products.ts`, y los 9 productos de `other-products.ts` nunca se migraron al catálogo de la API (L16). Pendiente de decisión del cliente: migrarlos o dejar el catálogo solo con equipos.
  - Verificación: `go vet`, `gofmt -l`, `go test ./...` (catalog, catalogschema, config, httpapi, schemagen, jsonstore), `pnpm gen:check` (schemas + `generated.ts` frescos), `pnpm contracts:typecheck` y `contracts:check` contra API real en `:8098` (8/8). Sin commitear.

- **L18** — Catálogo local completo (2026-12-01). El cliente aceptó migrar los 9 productos de `other-products.ts` para que los filtros devuelvan datos: «Sí, migrar los 9».
  - `apps/api/data/products.json` pasa de 7 a 16 productos: equipos 7, monitores 4, componentes 2, impresoras 2, repuestos 1. `categories.json` no cambia (ya declaraba los 5 slugs, que es lo que rompía el filtro con lista vacía).
  - Mismo criterio que L16: `slug`/`model`/`category`/`price`/`specs`/`alt` salen de `other-products.ts`; `image.url` con la ruta `/media/<carpeta>/<fichero>` y `width`/`height` leídos del fichero real con sharp (1024×1024 en los 9). Precios y specs siguen siendo provisionales (el fichero fuente lo advierte). Script temporal de migración borrado; no se versiona ningún JSON (S5).
  - Verificación en vivo en `:8098`: `catalogue loaded products=16 categories=5`; `/products` 16; `?category=equipos` 7, `monitores` 4, `componentes` 2, `impresoras` 2, `repuestos` 1; `/products/teclado-dell-gamora-15-5567` 200; `/categories/componentes` 200 sin `image`; `contracts:check` 8/8 «Contract satisfied.».
