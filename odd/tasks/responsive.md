# Responsive site-wide pass

Branch: `feat/backend-api` · Delivery: single branch, work-unit commits · Checks: `pnpm lint`, `pnpm check`, `pnpm build` + measured layout (CDP, see Log).

## Specs

- **S1 — No horizontal overflow.** Every route (`/`, `/equipos`, `/equipos/[slug]`, `/otros-productos`, `/otros-productos/[cat]`, `/otros-productos/[cat]/[slug]`, `/carrito`, `/contacto`, `/login`, `/cuenta`, `/cuenta/*`, `/trabaja-con-nosotros`, `/buscar`) must satisfy `document.documentElement.scrollWidth === window.innerWidth` at 360, 390, 480, 640, 768, 900, 1024 and 1280 CSS px.
- **S2 — Footer.** Current `grid-template-columns: 1.5fr 1fr 1fr 1fr` is the global 581px floor. 4 columns → 2 at ≤900 → 1 at ≤560, brand block first.
- **S3 — Hero.** `hero__inner` is a two-column grid with a single child, so the copy takes ~51% of the width at every size. One column at ≤900; the 620px min-height and 88/72 padding shrink at ≤560.
- **S4 — Offers.** 3 columns → 2 at ≤900 → 1 at ≤560.
- **S5 — Bento.** 2 columns → 1 at ≤700; `--wide` items already span the row.
- **S6 — Catalog (equipos / otros-productos category).** `260px | 1fr` sidebar + 3-column grid → single column at ≤900 (filters above the results), grid 3 → 2 at ≤900 → 1 at ≤560.
- **S7 — Product detail.** `detail` 2 → 1 at ≤900; specs 2 → 1 at ≤560; price steps down one size at ≤560.
- **S8 — Otros productos index.** Categories 4 → 2 at ≤900 → 1 at ≤560; `others` 2 → 1 at ≤700.
- **S9 — Trabaja con nosotros.** Steps 4 → 2 at ≤900 → 1 at ≤560; form 2 → 1 at ≤700.
- **S10 — Contacto.** Details 3 → 2 at ≤900 → 1 at ≤560; form 3 → 1 at ≤900.
- **S11 — Already-responsive pages stay correct.** `carrito`, `cuenta`, `cuenta/*`, `buscar` keep their behaviour and stop overflowing once the footer floor is gone.
- **S12 — Breakpoint vocabulary.** New rules use 900 and 560, plus 700 where a two-column block needs it. Nothing below 360 needs support.

## Tasks

| ID | Spec | Route | Status |
| --- | --- | --- | --- |
| T1 | S2 | inline | done |
| T2 | S3, S4, S5 | inline | done |
| T3 | S6, S7, S8 | inline | done |
| T4 | S9, S10 | inline | done |
| T5 | S1, S11, S12 | inline | done — 16 routes × 8 widths, 0 overflows |

## Log

**L1 (user, verbatim):** "Ok listo. Vamos ahora con el responsive, mira a ver donde hace falta añadir responsive ya agregalo."

**L2 — audit.** Measured `scrollWidth` at 360/480/640/768/900/1024 on 11 routes. Result: every route had a hard floor of 581px at both 360 and 480; nothing overflowed at ≥640. Offenders at 360: `footer__inner` (4 fixed columns ending exactly at 581), `catalog` (260px sidebar + 3 columns), `detail` (2 columns), `contact__details` (3), `categories` (4), `steps` (4), `others` (2), `form` (3/2), plus `Offers`/`Bento` 3 and 2 columns. `CategoryTiles` wraps by itself (`flex-wrap: wrap`, 250px tiles) and `ProductsCarousel` scrolls (`overflow-x: auto`), so both were already safe.

**L3 — already responsive.** `carrito` (900/560), `cuenta` (720), `cuenta/configuracion` (720), `cuenta/facturas` and `cuenta/pedidos` (820/560), `buscar` (1000/620) and `Navbar` (966/760/1239) needed no change; their overflow came entirely from the footer floor.

**L4 — verification.** No automated test runner exists in `apps/web` (scripts: dev, build, preview, check, lint, lint:fix), so the check is lint + `astro check` + `build` plus a measured audit across 8 widths and a screenshot pass. Recorded per task below.

**L5 — result.**
- Measured audit after the change: 16 routes (`/`, `/equipos`, `/equipos/asus-tuf-a15`, `/otros-productos`, `/otros-productos/monitores`, `/otros-productos/monitores/asus-tuf-32-curvo`, `/carrito`, `/contacto`, `/login`, `/cuenta`, `/cuenta/facturas`, `/cuenta/pedidos`, `/cuenta/configuracion`, `/trabaja-con-nosotros`, `/buscar?q=rog`, `/buscar?q=zzz`) × 8 widths (360, 390, 480, 640, 768, 900, 1024, 1280) = 128 combinations, **0 horizontal overflows**; ran twice with the same result.
- Before the change every route had `doc 581` at 360, 390 and 480.
- Screenshot pass at 390 and 768: home (hero, offers, categories, bento, carousel, footer), catalogue, product detail, otros productos, contacto, trabaja, carrito, cuenta, buscar, plus 1280 for regression. Nothing squashed or clipped.
- Hero scrim: the left-to-right gradient stopped covering the copy once it spans the full width, so the tail of the heading sat on the brightest part of the photo. Below 900px the scrim is now top-to-bottom.
- `pnpm lint`, `pnpm check` (0 errors, 0 warnings, 46 files) and `pnpm build` all pass.
- Known gap: the audit script lives outside the repo (`tmp/audit.mjs`), so nothing in CI pins this. A future change can reintroduce a floor without failing anything; adding a layout check needs a test runner in `apps/web`.
- Note for whoever repeats this: an audit taken immediately after an edit can report a bogus `doc 2320` on `/` while the dev server is still recompiling. Wait for the page to settle (or measure twice) before trusting a failure.

