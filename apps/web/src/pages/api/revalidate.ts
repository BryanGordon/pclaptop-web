import type { APIRoute } from 'astro'
import { API_URL } from '../../lib/api-url'

export const prerender = false

/**
 * Publish webhook. Sanity calls this after a document is published, and the
 * handler has two jobs in a fixed order:
 *
 *   1. Flush the API's in-memory catalogue cache.
 *   2. Only then purge the cached pages.
 *
 * The order is the whole point: purging a page first makes the next visitor
 * regenerate it from the API's stale copy, and that HTML is then cached for
 * another day with a fresh timestamp. Old data laundered into a new page is the
 * one failure nobody notices.
 *
 * Without `REVALIDATE_SECRET` the endpoint refuses to run, and if the API refuses
 * the flush nothing is purged: a 502 is better than a silently wrong cache.
 */
interface Change {
  _type?: string
  slug?: string
  category?: string
  previousCategory?: string
  operation?: string
}

const CATALOGUE_TAGS = ['page:home', 'page:equipos', 'page:otros']

const respond = (body: unknown, status = 200): Response =>
  new Response(JSON.stringify(body), {
    status,
    headers: {
      'content-type': 'application/json; charset=utf-8',
      'cache-control': 'no-store',
    },
  })

/** Constant-time comparison, so the secret cannot be guessed byte by byte. */
const secretsMatch = (provided: string, expected: string): boolean => {
  if (provided.length !== expected.length) return false
  let difference = 0
  for (let index = 0; index < provided.length; index += 1) {
    difference |= provided.charCodeAt(index) ^ expected.charCodeAt(index)
  }
  return difference === 0
}

const providedSecret = (request: Request): string => {
  const header = request.headers.get('x-revalidate-secret')
  if (header) return header

  const authorization = request.headers.get('authorization') ?? ''
  return authorization.startsWith('Bearer ') ? authorization.slice('Bearer '.length) : ''
}

const asString = (value: unknown): string | undefined =>
  typeof value === 'string' && value.trim() !== '' ? value.trim() : undefined

/**
 * Accepts the recommended Sanity projection (`{_type, slug, category}` with
 * strings) and also a raw document, where `slug` is `{current}` and `category`
 * is a reference. The reference cannot be resolved here, so a raw document falls
 * back to purging the catalogue listings.
 */
const readChange = (raw: unknown): Change => {
  if (typeof raw !== 'object' || raw === null) return {}
  const document = raw as Record<string, unknown>

  const slugField = document.slug
  const slug =
    asString(slugField) ??
    (typeof slugField === 'object' && slugField !== null
      ? asString((slugField as Record<string, unknown>).current)
      : undefined)

  return {
    _type: asString(document._type),
    slug,
    category: asString(document.category),
    previousCategory: asString(document.previousCategory),
    operation: asString(document.operation),
  }
}

/**
 * Which cached pages a change touches. A product edit also changes its category
 * listing and the home offers; a category edit changes the home tiles. A product
 * moved between categories leaves the old category listing stale, so that page
 * is purged too. Unknown documents purge the three catalogue listings only —
 * never the whole site.
 */
const tagsFor = (change: Change): string[] => {
  const tags = new Set<string>(CATALOGUE_TAGS)

  if (change._type === 'product' && change.slug) tags.add(`product:${change.slug}`)
  if (change._type === 'category' && change.slug) tags.add(`page:category:${change.slug}`)
  if (change._type === 'product' && change.category && change.category !== 'equipos') {
    tags.add(`page:category:${change.category}`)
  }
  if (
    change._type === 'product' &&
    change.previousCategory &&
    change.previousCategory !== 'equipos' &&
    change.previousCategory !== change.category
  ) {
    tags.add(`page:category:${change.previousCategory}`)
  }

  return [...tags]
}

export const POST: APIRoute = async ({ request, cache }) => {
  const secret = process.env.REVALIDATE_SECRET
  if (!secret) {
    return respond({ error: 'REVALIDATE_SECRET is not configured on this site' }, 500)
  }
  if (!secretsMatch(providedSecret(request), secret)) {
    return respond({ error: 'invalid revalidation secret' }, 401)
  }

  const rawBody = await request.text()
  let raw: unknown = {}
  if (rawBody.trim() !== '') {
    try {
      raw = JSON.parse(rawBody)
    } catch {
      return respond({ error: 'the request body is not JSON' }, 400)
    }
  }

  let flush: Response
  try {
    flush = await fetch(`${API_URL}/internal/cache/flush`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${secret}` },
    })
  } catch {
    return respond({ error: 'the catalogue API is unreachable; nothing was purged' }, 502)
  }
  if (!flush.ok) {
    return respond(
      { error: `the catalogue API refused the flush (${flush.status}); nothing was purged` },
      502
    )
  }

  const change = readChange(raw)
  const tags = tagsFor(change)

  if (cache) {
    cache.set(false)
    await cache.invalidate({ tags })
  }
  return respond({ ok: true, purged: cache ? tags : [], change })
}
