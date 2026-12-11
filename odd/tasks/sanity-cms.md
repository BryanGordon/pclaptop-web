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

## Tasks

| ID | Task | Specs | Route | Status | Evidence |
| --- | --- | --- | --- | --- | --- |
| T1 | Scaffold del Studio con `pnpm create sanity@latest` en `apps/studio` | S1, S2, S3 | inline | done | `apps/studio` creado con template `clean`, TypeScript, `--no-install` y `--no-git` |
| T2 | Schemas `product`, `category`, `filterVocabulary`, `price`, `imageWithAlt`, `productTags` | S4, S5, S6 | inline | done | Typecheck y lint pasan |
| T3 | Configuración del Studio: título, estructura del catálogo y singleton de filtros | S4, S5 | inline | done | `sanity.config.ts` con catálogo y vocabulario singleton |
| T4 | Scripts en el `package.json` raíz y documentación del Studio | S2, S8 | inline | done | Scripts `studio*` y README del Studio |
| T5 | Instalar dependencias, typecheck y build | S8 | inline | done | `pnpm install`, `typecheck`, `lint` y `build` pasan |
| T6 | Smoke test del Studio en desarrollo | S8 | inline | done | `sanity dev` arranca en `http://localhost:3333/` |

## Log

- **L1** — Pedido del usuario (verbatim, 2026-12-10): "Perfecto no hace falta hacer commit del documento ya que lo voy a guardar en otro sitio para futuras integraciones en otros proyectos.\nAhora quedaria implementar el CMS, vamos a usar sanity como Headless CMS, pensaba hacerlo desde web la configuracion pero requiere la instalacion, usa pnpm create sanity@latest para empezar a usarlo."

- **L2** — Credenciales del proyecto (2026-12-10): project ID `8egd5wh9`, organization ID `on5egmb7r`. El dataset existente es `production`.

- **L3** — Scaffold ejecutado con `pnpm create sanity@latest -y --project 8egd5wh9 --dataset production --output-path apps/studio --template clean --typescript --package-manager pnpm --no-install --no-git --no-skills --no-mcp`. El CLI creó el Studio con Sanity 7 y no instaló dependencias.

- **L4** — Alcance de esta fase: schemas y Studio. La API Go sigue leyendo `apps/api/data/*.json`; la integración con Sanity queda para la siguiente tarea.

- **L5** — Implementación (2026-12-10): schemas `product`, `category`, `filterVocabulary`, `price`, `imageWithAlt` y `productTags`; estructura del Studio con catálogo y singleton de filtros; scripts `studio`, `studio:build`, `studio:typecheck`, `studio:lint` y `studio:deploy` en el `package.json` raíz; README del Studio y del monorepo actualizados. `pnpm install`, `typecheck`, `lint` y `build` pasan. `sanity dev` arranca en `http://localhost:3333/`. El build muestra un warning de `appId` no configurado y otro de Vite (`experimental.nativeMagicString`), ninguno bloqueante. Sin commit.

- **L6** — Revisión del usuario (verbatim, 2026-12-10): "He revisado el codigo de Sanity y todo esta bien, haz el commit y seguimos con un par de cosas antes de pasar a conectar Sanity." Commit `c2fdbcb` — `feat(studio): scaffold Sanity Studio with catalogue schemas` con `README.md`, `package.json`, `pnpm-lock.yaml` y `apps/studio/**`. Checks ejecutados antes del commit: `pnpm studio:typecheck` limpio, `pnpm studio:lint` limpio, `pnpm build` (31 páginas) correcto, `pnpm lint` del front limpio. El lockfile solo añade el importer de `apps/studio` y re-resuelve peers; las versiones existentes quedan dentro de sus rangos declarados. `odd/tasks/sanity-cms.md` queda sin commitear porque el usuario lo guarda por fuera.

- **L7** — Migración de contenido (2026-12-10). Pedido del usuario (verbatim): "Ahora pasa toda la informacion a sanity pero todavia no conectes la api, solo la informacion." Se añade `apps/studio/scripts/import-catalog.mjs` (`pnpm --filter @pclaptop/studio import:catalog`) con ids deterministas (`product-<slug>`, `category-<slug>`, singleton `filterVocabulary`) y `createOrReplace`, así que es idempotente. Lee `apps/api/data/*.json`, sube las imágenes reales de `media/` como assets y escribe todo en el dataset `production`. Resultado en el dataset: 7 categorías, 19 productos, 1 vocabulario, 16 productos con imagen y 16 assets distintos; referencias de categoría y `alt` verificados con GROQ. Avisos: los 3 productos de prueba (`dell-g7`, `dell-g7-new`, `dell-g7-new2`) no tienen imagen real (sus urls son "algo"/"new url") y los 3 productos en oferta (`asus-tuf-a15`, `asus-v16`, `asus-rog-strix-g16`) no tienen `offerPrice`, así que el Studio mostrará error de validación hasta que se les asigne precio. Las categorías de prueba `mouse` y `prueba-auth` se importaron tal cual porque el pedido fue "toda la información". La API Go sigue leyendo los JSON: no se tocó nada del backend.

- **L8** — Decisión de visibilidad (2026-12-10). Se comprobó que el dataset `production` es de lectura pública: una query GROQ sin token devolvió `19` productos. El usuario decidió (verbatim): "Vamos a dejarlo publico por ahora." Consecuencia para la fase de integración: la API Go puede leer con el project ID y el CDN, sin read token; solo las escrituras (Studio, import) necesitan credenciales. Si más adelante se pasa a privado, hará falta un read token en el backend.
