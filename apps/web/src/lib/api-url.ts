/**
 * Base URL of the API, resolved once for the whole storefront.
 *
 * The catalogue reads it while building and the auth calls read it in the
 * browser, so it has one name: `PUBLIC_API_URL`. Astro inlines `PUBLIC_`
 * variables into the client bundle, which is what makes the browser calls work.
 */
const configured = import.meta.env.PUBLIC_API_URL as string | undefined

export const API_URL = (
  configured && configured.trim() !== '' ? configured : 'http://localhost:8080'
).replace(/\/+$/, '')
