/**
 * Base URL of the API, resolved once for the whole storefront.
 *
 * Server-side code needs an absolute location, so `API_URL` is always absolute.
 * The browser stays on the storefront origin only where the proxy exists, which
 * keeps the `SameSite=Lax` cookie first-party; elsewhere it uses `API_URL`
 * directly, as it did before the proxy. Both values are inlined at build time.
 */
const configured = import.meta.env.PUBLIC_API_URL as string | undefined
const configuredBrowser = import.meta.env.PUBLIC_BROWSER_API_URL as string | undefined

const trim = (value: string): string => value.replace(/\/+$/, '')

export const API_URL = trim(
  configured && configured.trim() !== '' ? configured : 'http://localhost:8080'
)

/**
 * Base for the calls the browser makes. Unset means "use `API_URL`", the
 * baseline for development, `astro preview` and any host without the proxy.
 * Netlify sets `PUBLIC_BROWSER_API_URL="/"` (see netlify.toml), which trims to
 * the storefront origin so requests go through `/api/v1/*`.
 */
export const BROWSER_API_URL = trim(
  configuredBrowser && configuredBrowser.trim() !== ''
    ? configuredBrowser
    : API_URL
)
