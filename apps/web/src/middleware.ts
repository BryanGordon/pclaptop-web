import { defineMiddleware } from 'astro:middleware'

/**
 * The browser is the one cache nothing can purge, so it has to be told to ask.
 * Every HTML response leaves with `max-age=0, must-revalidate`: the visitor
 * always revalidates against the CDN, which answers in milliseconds (304 when
 * nothing changed). The CDN keeps its own copy for a day — `Astro.cache.set` in
 * each catalogue page — and the publish webhook invalidates it.
 *
 * Hashed assets under `/_astro/` are immutable and are configured in
 * `netlify.toml`; nothing here touches them.
 */
export const onRequest = defineMiddleware(async (_context, next) => {
  const response = await next()
  const contentType = response.headers.get('content-type') ?? ''

  if (!contentType.includes('text/html')) return response

  const headers = new Headers(response.headers)
  headers.set('Cache-Control', 'public, max-age=0, must-revalidate')

  return new Response(response.body, {
    status: response.status,
    statusText: response.statusText,
    headers,
  })
})
