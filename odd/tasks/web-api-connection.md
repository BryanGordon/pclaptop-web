# Conectar el front con la API

Rama `feat/backend-api`. Runner: `pnpm build` (requiere la API levantada con `pnpm api`), `pnpm check`, `pnpm lint`, `go test ./...`. API por defecto en `http://localhost:8080`.

## Specs

- **S1** — "vamos a conectar la API con el front que era lo unico que hacia falta": el catálogo de `apps/web` se lee de la API Go, no de archivos TS locales.
- **S2** — "primero solo haz la conexion con la API": los filtros del catálogo, Sanity y el contenido editorial quedan fuera de esta fase.
- **S3** — "primero probamos la funcionabilidad y la integridad del front con el back": al terminar, el build renderiza el contenido que devuelve la API y se comprueba contra ella.
- **S4** — Suposición de alcance: el sitio sigue siendo estático (SSG). Los datos se piden en tiempo de build; `astro dev` los pide por petición. Si la API no está, el build falla con un mensaje claro.
- **S5** — Los datos salen tal cual de la API, incluidos los registros de prueba (`dell-g7`, `dell-g7-new2`, categorías `mouse` y `prueba-auth`). No se limpia ni se filtra nada por código.
- **S6** — Las imágenes del catálogo las sirve la web en `/media/*` a partir del `media/` del monorepo: middleware de Vite en desarrollo y copia a `dist/media` en el build, sin duplicar archivos en git.
- **S7** — Los azulejos de categorías del home (`data/categories.ts`) siguen siendo locales: son un activo de diseño con fotos que la API todavía no expone.
- **S8** — URL de la API configurable con `PUBLIC_API_URL`; por defecto `http://localhost:8080`.

## Tasks

| ID | Task | Specs | Route | Status | Evidence |
| --- | --- | --- | --- | --- | --- |
| T1 | Capa de datos `src/lib/catalog.ts`: fetch tipado, mapeo al modelo de vista y helpers de href | S1, S4, S8 | inline | done | `700670f`/`5da5540`; `pnpm check` 0 errores |
| T2 | Servir `media/` en `/media/*` (dev + copia al build) | S6 | inline | done | `700670f`; 22 archivos en `dist/media`, 200 en dev y preview |
| T3 | Componentes y páginas consumen la API: equipos, detalle, otros productos, categoría, detalle, carrusel y ofertas | S1, S5 | inline | done | `5da5540`; build de 36 páginas |
| T4 | Borrar los módulos de datos ya muertos (`products.ts`, `other-products.ts`, `offers.ts`) | S1 | inline | done | `5da5540`; sin referencias en `src` |
| T5 | Checks e integración: `pnpm check`, `pnpm build` con API, `pnpm lint`, `go test ./...` | S3 | inline | done | ver L4 |

## Log

- **L1** — Pedido del usuario (verbatim, 2026-12-10): "Bien entonces vamos a conectar la API con el front que era lo unico que hacia falta. Primero probamos la funcionabilidad y la integridad del front con el back, y si todo esta bien procedemos con Sanity, pero primero solo haz la conexion con la API."

- **L2** — Alcance decidido: solo catálogo (productos, categorías, ofertas). Los filtros del `Catalog` siguen siendo un panel informativo; conectarlos es otra tarea. `data/banners.ts`, `careers.ts`, `contact.ts`, `invoices.ts` y `orders.ts` siguen locales porque no viven en la API.

- **L3** — Estrategia de imágenes: la API expone `image.url` con rutas relativas (`/media/...`). La web las sirve ella misma para que la URL funcione igual en desarrollo y en producción, sin acoplar el host del API al HTML y sin CORS. Cuando llegue Sanity las URLs serán absolutas del CDN y la misma capa las pasa tal cual.

- **L4** — Verificación con la API levantada (`700670f`, `5da5540`):
  - `pnpm check` → 41 archivos, 0 errores; `pnpm lint` → limpio; `go test ./...` → todos los paquetes ok.
  - `pnpm build` → 36 páginas. Conteos contra la API: 10 tarjetas en `/equipos` (10 equipos), `monitores` 4, `componentes` 2, `impresoras` 2, `repuestos` 1, `mouse` 0 y `prueba-auth` 0 (existen como categorías); 3 ofertas y 10 ítems en el carrusel del home.
  - Precio y specs vienen del API: `dell-g7` pinta su precio 1700 y `asus-vivobook-15` 950.
  - Imágenes: `dist/media` recibe los 22 archivos y los `<img src="/media/pcs/...">` responden 200 tanto en `astro dev` (`:4322`) como en `astro preview`, con `Content-Type: image/webp`; una ruta inexistente da 404 y `..%2f..%2fpackage.json` también.
  - Falla esperada: `PUBLIC_API_URL=http://127.0.0.1:9 pnpm build` → `Cannot reach the catalogue API at http://127.0.0.1:9/api/v1/products?category=equipos. Is it running? (pnpm api)` y exit 1.

- **L5** — Hallazgos de integridad que vienen de los datos, no del código (a limpiar cuando toque Sanity): los registros de prueba aparecen en el sitio (`dell-g7`, `dell-g7-new`, `dell-g7-new2` como equipos; `mouse` y `prueba-auth` como categorías con 0 productos) y esos tres productos traen `image.url = "algo"`, así que su `<img>` apunta a una ruta inexistente. Los tres productos en oferta (`asus-tuf-a15`, `asus-v16`, `asus-rog-strix-g16`) siguen sin `offerPrice`.

- **L6** — Corregido tras crear un producto desde Yaak: la memoización pensada para el build también actuaba en `astro dev`, así que el servidor de desarrollo servía una foto congelada del catálogo (10 equipos con la API ya en 11) hasta reiniciarlo. Ahora `once()` solo memoiza cuando `import.meta.env.PROD`, de modo que desarrollo pide en cada petición y el build sigue haciendo una sola petición por recurso. Verificado en el servidor de desarrollo que ya estaba corriendo: pasó a 11 tarjetas y `/equipos/prueba-api-connec` sin reiniciar. Tras `pnpm build`: 37 páginas y 11 equipos. De paso quedó comprobado el contrato de escritura: `POST /api/v1/products` responde **201 Created** (`create.go:51`) y `PUT` responde **200** (`update.go:45`).


- **L7** — Pedido del usuario (verbatim, 2026-12-10): «Ok, recuerda que no debes hacer los commits hasta que yo te lo diga. Bien ahora solo quedaria conectar la API con Sanity para gestionar los datos desde ahi. Quita las conexiones de la API que no vamos a utilizar desde el front. Cierra el puerto 8080 que estabas utilizando para la API y acuerdate de eliminar los archivos temp.» Antes de tocar código se preguntó el alcance del recorte y el usuario eligió «Todo lo que el front no llama».

- **L8** — Recorte del API (2026-12-10, sin commit). El front solo llama `GET /api/v1/products`, `GET /api/v1/categories` y `/api/v1/auth/*`; el resto del catálogo desaparece. Fuera: `POST`/`PUT`/`PATCH`/`DELETE` de productos y categorías, `GET /api/v1/products/{slug}` y `GET /api/v1/categories/{slug}` (los detalle se construyen desde la lista ya descargada). Archivos borrados: `create.go`, `update.go`, `delete.go` y sus cuatro tests. Las dos colecciones pasan a `allowGet`, así que cualquier verbo de escritura responde `405` con `Allow: GET`; una ruta por slug ahora cae en `notFound` → `404 not_found`. Los helpers de cuerpo (`readJSONBody`, `hasJSONMediaType`, `decodeJSON`) se mueven a `body.go` porque el login los usa. `httpapi_test.go`: `TestMethodNotAllowed` queda en las dos colecciones con `Allow: GET`, `TestRemovedItemRouteIsA404` fija el 404, y los tests de recurso se van. `check-api.ts`: fuera las sondas de recurso y de escritura; entran integridad referencial, 404 de la ruta borrada y 405 con `Allow: GET` para `POST`/`PUT`/`PATCH`/`DELETE`. Se conservan las escrituras del puerto `store.Store` y del adaptador `jsonstore` (junto a sus tests) a propósito: el adaptador será reemplazado por el lector del CMS, y mover dos veces el mismo código no aporta. Verificación: `go build`, `go vet` y `go test ./...` limpios.

- **L9** — Una sola URL de API (2026-12-10, sin commit). `auth.ts` leía `PUBLIC_API_BASE_URL` y `catalog.ts` leía `PUBLIC_API_URL`: configurar una dejaba la otra en el valor por defecto. Ahora `src/lib/api-url.ts` resuelve `API_URL` una vez y lo importan ambos módulos; el export `API_BASE_URL` desaparece (no lo importaba nadie más). `pnpm check` → 42 archivos, 0 errores; `pnpm lint` limpio.

- **L10** — Limpieza (2026-12-10). Proceso 5744 (el `pnpm api`) terminado: `8080/healthz` → `000`. Borrado `/tmp/probe.json`, el único scratch creado; `git status` limpio.
