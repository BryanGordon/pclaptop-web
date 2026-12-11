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
| T1 | Capa de datos `src/lib/catalog.ts`: fetch tipado, mapeo al modelo de vista y helpers de href | S1, S4, S8 | inline | done | typecheck y build |
| T2 | Servir `media/` en `/media/*` (dev + copia al build) | S6 | inline | done | imágenes 200 en build |
| T3 | Componentes y páginas consumen la API: equipos, detalle, otros productos, categoría, detalle, carrusel y ofertas | S1, S5 | inline | done | build de 31+ páginas |
| T4 | Borrar los módulos de datos ya muertos (`products.ts`, `other-products.ts`, `offers.ts`) | S1 | inline | done | grep sin usos |
| T5 | Checks e integración: `pnpm check`, `pnpm build` con API, `pnpm lint`, `go test ./...` | S3 | inline | done | ver log |

## Log

- **L1** — Pedido del usuario (verbatim, 2026-12-10): "Bien entonces vamos a conectar la API con el front que era lo unico que hacia falta. Primero probamos la funcionabilidad y la integridad del front con el back, y si todo esta bien procedemos con Sanity, pero primero solo haz la conexion con la API."

- **L2** — Alcance decidido: solo catálogo (productos, categorías, ofertas). Los filtros del `Catalog` siguen siendo un panel informativo; conectarlos es otra tarea. `data/banners.ts`, `careers.ts`, `contact.ts`, `invoices.ts` y `orders.ts` siguen locales porque no viven en la API.

- **L3** — Estrategia de imágenes: la API expone `image.url` con rutas relativas (`/media/...`). La web las sirve ella misma para que la URL funcione igual en desarrollo y en producción, sin acoplar el host del API al HTML y sin CORS. Cuando llegue Sanity las URLs serán absolutas del CDN y la misma capa las pasa tal cual.
