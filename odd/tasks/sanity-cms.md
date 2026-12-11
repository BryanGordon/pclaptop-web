# CMS con Sanity

Rama `feat/backend-api`. Runner del Studio: `pnpm --filter @pclaptop/studio typecheck` y `pnpm --filter @pclaptop/studio build`. Proyecto Sanity `8egd5wh9`, dataset `production`, organización `on5egmb7r`. Commiteado en `c2fdbcb` (este documento no se commitea).

## Specs

- **S1** — "vamos a usar sanity como Headless CMS": Sanity es el CMS del catálogo.
- **S2** — "usa pnpm create sanity@latest para empezar a usarlo": el Studio se crea con el CLI oficial y vive en `apps/studio`, dentro del workspace de pnpm.
- **S3** — Proyecto `8egd5wh9`, dataset `production`, organización `on5egmb7r`.
- **S4** — El modelo de contenido cubre los recursos que ya existen en la API: `product`, `category` y el vocabulario de filtros.
- **S5** — "las tags las va a crear el usuario en el CMS": las marcas, CPUs, series de GPU, RAM y almacenamiento se editan en el CMS sin tocar código.
- **S6** — Los títulos y descripciones visibles del Studio se muestran en español porque los usará el cliente; los identificadores, nombres de campos y comentarios del código quedan en inglés.
- **S7** — Suposición de alcance: esta fase deja el Studio y los schemas listos. La conexión de la API Go con Sanity se hará en una tarea posterior; no se cambia todavía el origen de datos del catálogo.
- **S8** — Checks: `pnpm install`, `pnpm --filter @pclaptop/studio typecheck`, `pnpm --filter @pclaptop/studio build` y arranque del Studio en desarrollo.
- **S9** — El contenido de Sanity no reemplaza a `apps/api/data/*.json` en esta fase; los JSON siguen siendo la fuente de la API hasta la integración.

- **S10** — «Haz la conexion con Sanity»: la API lee el catálogo del dataset `production` con una sola query GROQ (productos, categorías y vocabulario de filtros) y lo proyecta al shape de siempre. El dataset es público: no hace falta token de lectura.
- **S11** — «las conexiones o codigo necesario para usar unicamente la api conservalas porque en algun momento podemos volver a utilizarlas»: el adaptador JSON, sus escrituras y sus tests se quedan intactos. `PCL_API_CATALOGUE_SOURCE=json` vuelve a él; el valor por defecto es `sanity`.
- **S12** — «ten en cuenta que el CMS es unicamente para que el cliente pruebe algo muy similar a lo real y que el proyecto de Sanity es gratuito y por tanto limitado»: la respuesta de Sanity se cachea `PCL_SANITY_CACHE_TTL` (60 s por defecto) para que las visitas no se conviertan en peticiones facturables. Si un refresco falla con caché caliente, se sirve la copia y se registra el motivo.
- **S13** — Un documento que el Studio marca como inválido se salta con un aviso que nombra el slug, en vez de impedir el arranque: el CMS es para que el cliente pruebe, y una ficha a medias no puede tumbar la demo. Una ficha que rompe una regla de catálogo (categoría o tag no declarado) se conserva y se registra, porque el dato solo es tan correcto como el contenido.
- **S14** — Checks: `go build`, `go vet`, `go test ./...`, `pnpm contracts:check` contra la API levantada, `pnpm build` y comprobación de que las imágenes del build son URLs del CDN de Sanity.

## Tasks

| ID | Task | Specs | Route | Status | Evidence |
| --- | --- | --- | --- | --- | --- |
| T1 | Scaffold del Studio con `pnpm create sanity@latest` en `apps/studio` | S1, S2, S3 | inline | done | `apps/studio` creado con template `clean`, TypeScript, `--no-install` y `--no-git` |
| T2 | Schemas `product`, `category`, `filterVocabulary`, `price`, `imageWithAlt`, `productTags` | S4, S5, S6 | inline | done | Typecheck y lint pasan |
| T3 | Configuración del Studio: título, estructura del catálogo y singleton de filtros | S4, S5 | inline | done | `sanity.config.ts` con catálogo y vocabulario singleton |
| T4 | Scripts en el `package.json` raíz y documentación del Studio | S2, S8 | inline | done | Scripts `studio*` y README del Studio |
| T5 | Instalar dependencias, typecheck y build | S8 | inline | done | `pnpm install`, `typecheck`, `lint` y `build` pasan |
| T6 | Smoke test del Studio en desarrollo | S8 | inline | done | `sanity dev` arranca en `http://localhost:3333/` |
| T7 | Adaptador `sanitystore`: query GROQ única, caché TTL y validación por documento | S10, S12, S13 | inline | done | `go test ./...` y `go vet` limpios; 16 productos y 7 categorías en vivo |
| T8 | Configuración y cableado: `PCL_API_CATALOGUE_SOURCE`, `PCL_SANITY_*` y selección en `cmd/api` | S11 | inline | done | Arranca con Sanity sin variables; `=json` sigue leyendo los ficheros |
| T9 | Verificación en vivo contra `production` | S14 | inline | done | `contracts:check` 9/9, build de 33 páginas con imágenes del CDN |

## Log

- **L1** — Pedido del usuario (verbatim, 2026-12-10): "Perfecto no hace falta hacer commit del documento ya que lo voy a guardar en otro sitio para futuras integraciones en otros proyectos.\nAhora quedaria implementar el CMS, vamos a usar sanity como Headless CMS, pensaba hacerlo desde web la configuracion pero requiere la instalacion, usa pnpm create sanity@latest para empezar a usarlo."

- **L2** — Credenciales del proyecto (2026-12-10): project ID `8egd5wh9`, organization ID `on5egmb7r`. El dataset existente es `production`.

- **L3** — Scaffold ejecutado con `pnpm create sanity@latest -y --project 8egd5wh9 --dataset production --output-path apps/studio --template clean --typescript --package-manager pnpm --no-install --no-git --no-skills --no-mcp`. El CLI creó el Studio con Sanity 7 y no instaló dependencias.

- **L4** — Alcance de esta fase: schemas y Studio. La API Go sigue leyendo `apps/api/data/*.json`; la integración con Sanity queda para la siguiente tarea.

- **L5** — Implementación (2026-12-10): schemas `product`, `category`, `filterVocabulary`, `price`, `imageWithAlt` y `productTags`; estructura del Studio con catálogo y singleton de filtros; scripts `studio`, `studio:build`, `studio:typecheck`, `studio:lint` y `studio:deploy` en el `package.json` raíz; README del Studio y del monorepo actualizados. `pnpm install`, `typecheck`, `lint` y `build` pasan. `sanity dev` arranca en `http://localhost:3333/`. El build muestra un warning de `appId` no configurado y otro de Vite (`experimental.nativeMagicString`), ninguno bloqueante. Sin commit.

- **L6** — Revisión del usuario (verbatim, 2026-12-10): "He revisado el codigo de Sanity y todo esta bien, haz el commit y seguimos con un par de cosas antes de pasar a conectar Sanity." Commit `c2fdbcb` — `feat(studio): scaffold Sanity Studio with catalogue schemas` con `README.md`, `package.json`, `pnpm-lock.yaml` y `apps/studio/**`. Checks ejecutados antes del commit: `pnpm studio:typecheck` limpio, `pnpm studio:lint` limpio, `pnpm build` (31 páginas) correcto, `pnpm lint` del front limpio. El lockfile solo añade el importer de `apps/studio` y re-resuelve peers; las versiones existentes quedan dentro de sus rangos declarados. `odd/tasks/sanity-cms.md` queda sin commitear porque el usuario lo guarda por fuera.

- **L7** — Migración de contenido (2026-12-10). Pedido del usuario (verbatim): "Ahora pasa toda la informacion a sanity pero todavia no conectes la api, solo la informacion." Se añade `apps/studio/scripts/import-catalog.mjs` (`pnpm --filter @pclaptop/studio import:catalog`) con ids deterministas (`product-<slug>`, `category-<slug>`, singleton `filterVocabulary`) y `createOrReplace`, así que es idempotente. Lee `apps/api/data/*.json`, sube las imágenes reales de `media/` como assets y escribe todo en el dataset `production`. Resultado en el dataset: 7 categorías, 19 productos, 1 vocabulario, 16 productos con imagen y 16 assets distintos; referencias de categoría y `alt` verificados con GROQ. Avisos: los 3 productos de prueba (`dell-g7`, `dell-g7-new`, `dell-g7-new2`) no tienen imagen real (sus urls son "algo"/"new url") y los 3 productos en oferta (`asus-tuf-a15`, `asus-v16`, `asus-rog-strix-g16`) no tienen `offerPrice`, así que el Studio mostrará error de validación hasta que se les asigne precio. Las categorías de prueba `mouse` y `prueba-auth` se importaron tal cual porque el pedido fue "toda la información". La API Go sigue leyendo los JSON: no se tocó nada del backend.

- **L8** — Decisión de visibilidad (2026-12-10). Se comprobó que el dataset `production` es de lectura pública: una query GROQ sin token devolvió `19` productos. El usuario decidió (verbatim): "Vamos a dejarlo publico por ahora." Consecuencia para la fase de integración: la API Go puede leer con el project ID y el CDN, sin read token; solo las escrituras (Studio, import) necesitan credenciales. Si más adelante se pasa a privado, hará falta un read token en el backend.

- **L9** — Integración con Sanity (2026-12-10, sin commit). Pedido del usuario (verbatim): «Haz la conexion con Sanity, pero las conexiones o codigo necesario para usar unicamente la api conservalas porque en algun momento podemos volver a utilizarlas, no es necesario que crees mas archivos, por comentar el codigo en desuso basta, ten en cuenta que el CMS es unicamente para que el cliente pruebe algo muy similar a lo real y que el proyecto de Sanity es gratuito y por tanto limitado.» Decisión: Sanity es la fuente por defecto y el camino JSON se conserva entero (no se borra ni se comenta: queda como modo `PCL_API_CATALOGUE_SOURCE=json`, sin tocar su escritura atómica ni sus tests).

- **L10** — Implementación. Nuevo `internal/store/sanitystore`: una sola query GROQ (`*[_type=="product"]`, `*[_type=="category"]`, singleton `filterVocabulary`) proyectada al shape de la API (`slug.current`, `category->slug.current`, `image.asset->url` + `metadata.dimensions`, `tags`, `offerPrice`), caché con TTL y refresco bajo mutex; si el refresco falla y hay copia, se sirve la copia y se registra el fallo. Los documentos inválidos se saltan con un aviso que nombra el slug (S13). El filtrado y la ordenación que vivían en `jsonstore` se extraen a `internal/store/filter.go` (`store.MatchProduct`, `store.SortProducts`) para que los dos adaptadores compartan exactamente la misma semántica; `jsonstore` solo cambia las dos llamadas. `config` gana `PCL_API_CATALOGUE_SOURCE` (default `sanity`), `PCL_SANITY_PROJECT_ID` (`8egd5wh9`), `PCL_SANITY_DATASET` (`production`), `PCL_SANITY_API_VERSION` (`2024-10-01`), `PCL_SANITY_TOKEN` (vacío) y `PCL_SANITY_CACHE_TTL` (`60s`). `cmd/api` elige adaptador en un `switch` y arranca Sanity cargando en el acto: si Sanity no responde, el proceso sale con un error claro en vez de servir vacío.

- **L11** — Verificación en vivo (2026-12-10). API levantada con la configuración por defecto (sin variables): log `catalogue loaded from Sanity project=8egd5wh9 dataset=production products=16 categories=7`, con tres avisos nombrando `dell-g7`, `dell-g7-new` y `dell-g7-new2` (el Studio no tiene imagen para ellos). `GET /api/v1/products` → 16, con `image.url` del CDN y `width`/`height` reales (1024×1024). `pnpm contracts:check` → 9/9 (16 productos, 7 categorías, integridad referencial, 404 de la ruta borrada y 405 con `Allow: GET`). `pnpm build` → 33 páginas, 7 fichas de equipos, imágenes `https://cdn.sanity.io/images/...` y 0 referencias a `/media/` en el home. `8080` cerrado al terminar (`000`). Observación de datos: Sanity tiene la foto del import (19 documentos), así que `prueba-api-connec` y `prueba-api-connec2` (creados por POST después) solo existen en los JSON; las categorías `mouse` y `prueba-auth` siguen vacías.

- **L12** — Corrección de perspectiva (2026-12-10). La documentación de Content Lake confirma que con `apiVersion` anterior a `2025-02-19` la perspectiva por defecto es `raw`, que devuelve el borrador junto al publicado. Como el adaptador usa `2024-10-01`, la primera vez que el cliente guardara un cambio en el Studio habría llegado un segundo producto con el mismo slug y el cargador habría descartado uno de los dos. La query pide ahora `perspective=published` de forma explícita, con el comentario en `fetch` explicando por qué no se confía en el valor por defecto de la versión. Re-verificado: 16 productos, los mismos tres avisos de `dell-g7*`, `8080` cerrado.
