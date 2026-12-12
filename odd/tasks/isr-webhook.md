# ISR en Netlify + revalidación por webhook

Objetivo: que una publicación en Sanity llegue al visitante sin reconstruir el
sitio, y que el cacheo no se convierta en una fuente de datos viejos.
Rama: `feat/backend-api`. Runner: `pnpm build` (web), `go test ./...` (API).

## Specs

- **S1** — «Se va a desplegar en Netlify para que lo configures en base a eso. Implementa los cambios que acordamos.» Las rutas de catálogo (`/`, `/equipos`, `/equipos/[slug]`, `/otros-productos`, `/otros-productos/[category]`, `/otros-productos/[category]/[slug]`) se renderizan bajo demanda; el resto (`carrito`, `contacto`, `cuenta/*`, `login`, `trabaja-con-nosotros`) se prerenderiza con `export const prerender = true`.
- **S2** — Webhook de Sanity → `POST /api/revalidate` → **primero** flush de la caché de la API, **después** purga por etiqueta de las páginas afectadas. Si el flush no devuelve 200, no se purga nada y se responde 502. El orden es la regla: la capa profunda antes que la de arriba.
- **S3** — TTL de página 24 h (`maxAge: 86400`) como red de seguridad ante un webhook perdido.
- **S4** — El TTL de la API (60 s) se queda como amortiguador de oleadas, no como mecanismo de frescura. `POST /internal/cache/flush` con secreto compartido invalida la caché en memoria; sin `PCL_REVALIDATE_SECRET` la ruta no existe (404).
- **S5** — HTML con `Cache-Control: public, max-age=0, must-revalidate` para que el navegador pregunte siempre; assets con hash (`/_astro/*`) inmutables.
- **S6** — Netlify: `@astrojs/netlify` + `cacheNetlify()`, `output: 'server'` y `netlify.toml` para el monorepo.
- **S7** — Checks: `pnpm build`, `pnpm check`, `pnpm lint`, `go test ./...`, `go vet`, `gofmt`, y prueba local del webhook (401 sin secreto, 502 si la API no responde, 200 con flush + purga) y del flush de la API.

## Tasks

| ID | Tarea | Specs | Ruta | Estado |
| --- | --- | --- | --- | --- |
| T1 | `netlify.toml` + dependencia `@astrojs/netlify` | S6 | inline | done — `apps/web/netlify.toml` y `@astrojs/netlify@8.2.15` |
| T2 | `astro.config.mjs`: `output: 'server'`, adaptador y `cacheNetlify()` | S1, S6 | inline | done |
| T3 | Quitar `once()` de `catalog.ts` (trampa de datos viejos en proceso caliente) | S2 | inline | done |
| T4 | Rutas de catálogo dinámicas + etiquetas de caché + 404 | S1, S3 | inline | done |
| T5 | `prerender = true` en las páginas que no leen el catálogo | S1 | inline | done — 8 páginas |
| T6 | Middleware con `Cache-Control` de navegador para HTML | S5 | inline | done |
| T7 | `POST /api/revalidate` con secreto, flush primero y purga después | S2 | inline | done |
| T8 | API: `FlushCache()`, `POST /internal/cache/flush` y `PCL_REVALIDATE_SECRET` | S4 | inline | done — con `flush_test.go` |
| T9 | Docs (README raíz, README API, configuración del webhook en Sanity) y verificación | S7 | inline | done |

Riesgo: item 5 (delivery/environment: configuración de despliegue y una
dependencia nueva). No toca datos existentes, credenciales ni contratos que otros
consuman: `/api/v1/*` queda igual y el endpoint nuevo es operativo e interno.

## Log

- **L1** — Pedido (2026-12-11, verbatim): «Se va a desplegar en Netlify para que lo configures en base a eso. Implementa los cambios que acordamos.»

- **L2** — Decisiones cerradas en la conversación previa. (a) Render bajo demanda para catálogo y estático para el resto: el estático puro obligaba a reconstruir por cada cambio, que es justo lo que se quiere eliminar. (b) Frescura por webhook de Sanity, no por TTL: el TTL de página queda en 24 h como red de seguridad y el de la API en 60 s como amortiguador. (c) El orden flush→purga es obligatorio; al revés, la regeneración recachea datos viejos y el fallo es invisible. (d) El navegador necesita `max-age=0` en el HTML; la caché del navegador no se puede invalidar, solo gobernar con cabeceras.

- **L3** — Ruteo de Netlify resuelto sin `_redirects`: el adaptador emite el manifiesto del Frameworks API con `path: '/*'` y `preferStatic: true`, así que Netlify sirve el archivo estático cuando existe y llama a la función SSR para el resto. No hay que declarar redirecciones a mano.

- **L4** — El `netlify.toml` no puede vivir en la raíz con `base = "apps/web"`: en desarrollo el adaptador resuelve `base` contra la raíz de Vite y busca `apps/web/apps/web`, y `pnpm dev` muere. Se movió a `apps/web/netlify.toml` sin `base`; la base del monorepo se configura en los ajustes del sitio en Netlify, porque Netlify necesita saberla antes de leer el archivo.

- **L5** — El servidor local de edge functions del plugin de Netlify exige Deno, que este proyecto no necesita (el middleware de Astro queda dentro de la función SSR). `netlify({ devFeatures: { edgeFunctions: false } })` apaga solo ese servidor en desarrollo; el build de producción no cambia.

- **L6** — Evidencia de verificación (2026-12-11): `pnpm check` 0 errores / 0 warnings (44 archivos); `pnpm lint` limpio; `pnpm build` con 8 páginas prerenderizadas y la función SSR emitida; `gofmt -l` vacío, `go vet` limpio, `go test ./...` en verde incluidos los tests nuevos de flush. Prueba local con la API en `:8080` (`PCL_REVALIDATE_SECRET=devsecret`) y `astro dev` en `:4321`: flush sin secreto 401, con secreto incorrecto 401, con secreto correcto `{"flushed":true}`; webhook sin secreto 401, con secreto y API viva 200 con las etiquetas esperadas, con la API caída 502 y sin purgar. HTML responde `cache-control: public, max-age=0, must-revalidate`; producto y categoría inexistentes responden 404.

- **L7** — Pendiente fuera del código: el host público de la API y los valores de `PUBLIC_API_URL` y `REVALIDATE_SECRET` en Netlify, más el webhook en el proyecto de Sanity. Se documentan en el README; no se configuran desde aquí porque implican credenciales y decisiones del cliente.

- **L8** — Corregido antes de documentar el webhook: un borrado no trae documento en el payload, así que con la proyección simple la página del producto borrado quedaba cacheada hasta 24 h; y un producto movido de categoría dejaba la categoría vieja con el producto listado. La proyección ahora usa `coalesce(after()…, before()…)`, `delta::operation()` y `previousCategory`, y el handler purga también esa categoría anterior. Evidencia: borrado → `[page:home, page:equipos, page:otros, product:mouse-gamer, page:category:monitores]`; movimiento monitores→mouse → ambas categorías; vocabulario → solo los tres listados.
