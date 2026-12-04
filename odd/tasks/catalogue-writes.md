# Catálogo — creación por POST

Rama `feat/backend-api`. Runner: `go -C apps/api test ./...`. Verificación funcional: `pnpm gen:check`, `pnpm contracts:typecheck` y servidor real con `pnpm contracts:check`.

## Specs

- **S1** — «Bien entonces pasemos a realizar los metodos POST.»: `POST /api/v1/products` crea un producto y responde `201` con `{ "data": Product }` y `Location: /api/v1/products/<slug>`.
- **S2** — «Productos y categorías»: `POST /api/v1/categories` hace lo mismo con `Category` (mismo cuerpo que el recurso, `Location: /api/v1/categories/<slug>`).
- **S3** — «En los JSON del disco»: lo creado se persiste en `data/*.json` con escritura atómica (temporal + rename), un mutex serializa las escrituras y el snapshot en memoria se actualiza solo después de que el fichero esté escrito. Si la escritura falla, memoria y respuesta no cambian.
- **S4** — «El cliente lo envía» (slug): el cuerpo lleva `slug`, obligatorio, con el patrón de slug. Un slug ya existente responde `409 conflict` con «the resource already exists»: el mensaje no nombra el campo ni el valor ocupado, ambos van al log del servidor. El servidor no inventa sufijos.
- **S5** — `createdAt` no forma parte del cuerpo: lo sella el servidor con el reloj inyectable. Así `new` empieza a ser real para lo creado.
- **S6** — Validación: el cuerpo se valida contra el schema de entrada (campos obligatorios, patrones, `storage` no vacío), y el catálogo contra sus reglas (la categoría existe, las tags están en `filters.json`). Fallo → `400 invalid_body`; duplicado → `409 conflict`; `Content-Type` que no es `application/json` → `415 unsupported_media_type`; cuerpo por encima del límite → `413 payload_too_large`. El mensaje de un `invalid_body` de cuerpo es una frase fija («the body does not match the product contract» / «…category contract»): no nombra campos, patrones, propiedades ni reglas, porque eso describe cómo está construida la validación; el detalle va al log del servidor. Los errores de las reglas del catálogo nombran el valor ofensor (`category "x" does not exist`, `brand "y" is not a declared value`), nunca el vocabulario ni el mecanismo detrás.
- **S7** — «No hace falta auth en esta fase del proyecto, implementaremos el auth cuando lleguemos al CMS.»: los POST no llevan autenticación. Se documenta como deuda explícita: el puerto de escritura no debe exponerse fuera de local hasta que exista auth.
- **S8** — Contrato: el schema de entrada se genera desde los structs (`product-input.schema.json`) y el zod lo publica; el enum de códigos de error del contrato incluye los que usa la API.
- **S9** — Solo POST. `PUT`, `PATCH` y `DELETE` quedan fuera de esta fase y el router los rechaza con `405`.
- **S10** — «tambien te dije que teniamos que evitar que el usuario ingrese de manera manual» (width/height de `image`): las dimensiones son del servidor, no del cuerpo. El cuerpo de `POST /products` solo lleva `image.url` e `image.alt`; enviar `width` o `height` es `400 invalid_body`. En la entidad almacenada son opcionales y anulables: ausente o `null` significa «desconocido» y el cliente dimensiona la caja; si vienen, son enteros positivos, así que `0`, `-0` y negativos se rechazan.

## Tasks

| ID | Task | Specs | Route | Status |
| --- | --- | --- | --- | --- |
| T1 | `catalog`: `NewProduct`, `Product(createdAt)`, regla de referencia por producto | S1, S4, S5 | inline | hecho |
| T2 | `schemagen` + `catalogschema`: schema de entrada y su validación | S6, S8 | inline | hecho |
| T3 | `store`: `CreateProduct`/`CreateCategory`, `ErrConflict`, `ErrInvalid` | S1, S2 | inline | hecho |
| T4 | `jsonstore`: mutex, escritura atómica, snapshot y errores | S3, S6 | inline | hecho |
| T5 | `httpapi`: decodificación estricta, POST, códigos y `Location` | S1, S2, S6, S9 | inline | hecho |
| T6 | Contrato zod: schema de entrada y enum de códigos | S8 | inline | hecho |
| T7 | Documentación | S7, S8 | inline | hecho |
| T8 | Mensajes de error sin detalle interno (frase fija + detalle al log) | S6 | inline | hecho |
| T9 | El 409 no nombra el campo ni el valor: frase fija + detalle al log | S4 | inline | hecho |
| T10 | `image.width`/`height`: fuera del cuerpo, opcionales/anulables y positivos en la entidad | S10 | inline | hecho |

## Log

- **L1** — Petición (user, verbatim, 2026-12-03): «Bien entonces pasemos a realizar los metodos POST.»

- **L2** — Decisiones del cliente (2026-12-03): persistencia «En los JSON del disco»; alcance «Productos y categorías»; auth «No hace falta auth en esta fase del proyecto, implementaremos el auth cuando lleguemos al CMS.»; slug «El cliente lo envía».

- **L3** — Diseño (2026-12-03). El cuerpo de `POST /products` es un struct propio, `catalog.NewProduct`, y genera su propio documento (`product-input.schema.json`) en vez de reutilizar `Product`: aceptar `createdAt` y descartarlo en silencio habría convertido una errata del cliente en un producto con fecha de hoy. `TestProductInputIsTheEntityMinusCreatedAt` compara los conjuntos de propiedades de los dos schemas, así que añadir un campo a uno y olvidar el otro falla en vez de derivar. La regla de «la categoría existe / la tag está declarada» vive en el store (`catalog.ValidateProductAgainst`), no en el transporte: es una propiedad del catálogo completo y el adaptador es quien lo posee. Los errores de creación usan `store.ConflictError`/`store.InvalidError`, que desempaquetan al centinela (`errors.Is`) y su `Error()` es ya la frase para el cliente.

- **L4** — Escritura (2026-12-03). `jsonstore` pasa a tener `dir`, un `sync.RWMutex` y escritura atómica: documento con la misma indentación de 2 espacios y salto final, fichero temporal en el mismo directorio, `Sync`, `Rename`, y solo después se cambia el snapshot. El chequeo de slug duplicado ocurre bajo el mismo lock que la inserción (8 creaciones concurrentes del mismo slug → 1 éxito y 7 conflictos, verificado en test). Un fallo de escritura se prueba sustituyendo el directorio por un fichero: error, y el producto no queda en memoria.

- **L5** — Verificación (2026-12-03). `go test ./...`, `go vet ./...`, `gofmt -l` limpios; `pnpm gen:check` («schemas are up to date», «generated.ts is up to date») y `pnpm contracts:typecheck` limpios. Servidor real en `:8099` con una copia temporal de `data/`: POST producto → `201` + `Location` + `createdAt` del reloj (`2026-12-03T05:44:20.9125046Z`); duplicado → `409 conflict`; categoría inexistente → `400 invalid_body`; `createdAt` en el cuerpo → `400` con «additional properties 'createdAt' not allowed»; sin `Content-Type` → `415`; POST de categoría → `201`; `PUT` → `405` con `Allow: GET, POST`; `products.json` y `categories.json` de la copia reescritos con el registro nuevo; `PCL_API_URL=http://localhost:8099 pnpm contracts:check` → «Contract satisfied.» con las tres nuevas comprobaciones (405 con PUT, 415, 400).

- **L6** — Hallazgo (2026-12-03). `go test -race` no puede ejecutarse en esta máquina: `-race requires cgo` y no hay `gcc` en el PATH. La concurrencia queda cubierta por el test de 8 creaciones simultáneas (invariante: exactamente una gana), no por el detector de carreras.

- **L7** — Hallazgo (2026-12-03). `packages/contracts/scripts/check-api.ts` comprobaba el 405 con un `POST /api/v1/products`; con el endpoint ya existente eso habría creado un producto en la API viva. La comprobación pasa a `PUT` y se añaden dos sondas que no tocan el store (415 sin cuerpo JSON y 400 con `{}`), más una validación local de `newProductSchema`.

- **L8** — Commits (2026-12-03). `4072611` (`feat(catalog): describe the product creation body`: T1, T2, T6) y `c5a5606` (`feat(api): serve POST for products and categories`: T3, T4, T5, T7).

- **L9** — Corrección (user, verbatim, 2026-12-03): «Ok he probado los POST y tengo varias cosas que corregir y preguntarte. La primera hay un error en los mensajes, te hace falta un espacio antes de los "\n" para los saltos de linea, ahora se ven dentro del mensaje, aparte proporcionas mucha informacion irrelevante dentro del mensaje como los campos faltantes y los patrones de validacion de los datos, eso puede dar problemas de seguridad porque estamos dando informacion de como esta construida la api por debajo.»

- **L10** — Mensajes (2026-12-03, T8). El error crudo del validador de schema (varias líneas, campos faltantes, patrones, propiedades no permitidas) deja de viajar al cliente: `rejectBody` responde `400 invalid_body` con una frase fija por recurso y registra el detalle con `s.log.Warn`. Los motivos del store pasan a nombrar solo el valor: `category %q does not exist` y `%s %q is not a declared value` (la misma redacción que ya usaba el filtro de query, así que el vocabulario queda unificado). Un fallo de forma en el store — inalcanzable desde HTTP, que ya validó el cuerpo — responde también una frase genérica en vez del volcado del schema. `TestRejectedBodyKeepsTheRulesOutOfTheMessage` fija las dos mitades: el cuerpo no contiene `specs`, `model`, `image`, `required`, `pattern` ni `additional`, y el log sí contiene el detalle.

- **L11** — Corrección (user, verbatim, 2026-12-03): «Perfecto, me olvide de mencionartelo pero tambien pasa con los 409 conflict, muestra demasiada informacion sobre el slug y el valor que ya existe, solucionalo de la misma forma,»

- **L12** — Conflicto (2026-12-03, T9). El `409` deja de reenviar `slug "x" already exists`: `writeCreateError` registra el motivo con `s.log.Warn` y responde «the slug is already taken». El motivo del `store.ConflictError` pasa a ser detalle de operador (documentado en `store.go`); el `InvalidError` sigue siendo texto para el cliente. `TestConflictKeepsTheSlugOutOfTheMessage` fija que el cuerpo no contiene el slug y que el log sí. Commit `f2c5b4e`.

- **L13** — Corrección (user, verbatim, 2026-12-03): «Mejor pero sigue mencionando al slug, haz que muestre el error pero sin mencionar la parte que se compromete.
En la propiedad de image existen los valores de width y height como habiamos acordado pero tambien te dije que teniamos que evitar que el usuario ingrese de manera manual porque podria llegar a romper el front cuando se consuma y eso es un problema. Esos campos tambien podrian recibir los valores de nil para dejarlos en blanco porque ahora le estamos obligando a poner 0. Ademas en esos mismos campos aceptan valores de -0.»

- **L14** — Conflicto e imagen (2026-12-03, T9/T10). El `409` responde «the resource already exists»: ni el campo ni el valor. `Image.Width`/`Height` pasan a `*int` con `nullable,exclusiveMinimum=0`; el cuerpo usa un `NewImage` propio con solo `url` y `alt`, y `NewProduct.Product()` deja las dimensiones en nil. `schemagen.nullableAsAnyOf` convierte el `oneOf` del tag `nullable` en `anyOf` para que el contrato genere `z.union([z.number().int().gt(0), z.null()])` en vez de un refinamiento sin tipo. Tests: `TestValidateProduct` cubre dimensiones opcionales, `null`, `0`, `-0` y negativas; `TestValidateNewProduct` cubre `width` en el cuerpo; `TestProductInputIsTheEntityMinusServerOwnedFields` compara entidad e input (incluida la definición de la imagen). Verificación en vivo: POST sin dimensiones → `201` y el registro guardado no las lleva; `width` en el cuerpo → `400` genérico; duplicado → `409` «the resource already exists»; cargador con `"width": null` → arranca, con `"width": 0` → se niega a arrancar. `pnpm gen:check`, `pnpm contracts:typecheck`, `pnpm check` y `pnpm contracts:check` limpios.

- **L15** — Verificación independiente (2026-12-03). Un verificador read-only revisó `f2c5b4e..f52c672` con el documento completo: `VERDICT: pass` para S1, S3, S4, S5, S6, S8 y S10, sin bloqueantes. Sondas observadas: POST sin dimensiones → `201` y el registro sin `width`/`height`; `width`/`height` en el cuerpo → `400` genérico; duplicado → `409` sin `slug` ni el valor, con el valor en el log; hash de `products.json` idéntico tras los rechazos; cargador con `"width": null` arranca y con `"width": 0` se niega; `contracts:check` satisfecho. Su sonda HTTP queda como `TestCreateProductRejectsClientImageDimensions`.

