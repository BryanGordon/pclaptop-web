/**
 * Catalogue data layer: the only place the storefront knows where the catalogue
 * comes from. Pages and components consume the view models defined here, never
 * the API shapes.
 *
 * The site is static, so the data is read while building; `astro dev` reads it
 * on every request. When the API is not reachable the build fails with the URL
 * it could not read instead of rendering empty pages.
 */

/** API base URL. Override with PUBLIC_API_URL when the API lives elsewhere. */
const API_URL = (import.meta.env.PUBLIC_API_URL ?? 'http://localhost:8080').replace(/\/+$/, '')

export interface ProductImage {
  src: string
  /** Unknown dimensions are left undefined so the <img> does not lie about them. */
  width?: number
  height?: number
}

export interface Product {
  slug: string
  model: string
  /** Amount in major units of `currency` (1450 means 1450 USD). */
  price: number
  specs: string[]
  image: ProductImage
  imageAlt: string
}

export interface OtherProduct extends Product {
  /** Slug of the category the product belongs to, e.g. monitores. */
  category: string
}

export interface OtherCategory {
  slug: string
  label: string
  description: string
}

// Wire shapes: only the fields the storefront reads. The API is the source of
// truth for the rest and @pclaptop/contracts validates it on the Go side.
interface ApiImage {
  url: string
  alt: string
  width?: number | null
  height?: number | null
}

interface ApiPrice {
  amount: number
  currency: string
}

interface ApiProduct {
  slug: string
  model: string
  category: string
  price: ApiPrice
  specs: string[]
  image: ApiImage
}

interface ApiCategory {
  slug: string
  label: string
  description?: string
}

interface Collection<T> {
  data: T[]
  meta: { count: number }
}

const read = async <T>(path: string): Promise<T> => {
  const url = `${API_URL}${path}`

  let response: Response
  try {
    response = await fetch(url)
  } catch {
    throw new Error(`Cannot reach the catalogue API at ${url}. Is it running? (pnpm api)`)
  }

  if (!response.ok) {
    throw new Error(`The catalogue API answered ${response.status} for ${url}`)
  }

  return (await response.json()) as T
}

/**
 * One request per resource per build: otherwise the 36 pages ask for the same
 * three resources dozens of times. Development is deliberately uncached so a
 * record created in the API shows up on the next request. A failure is never
 * cached either, so the dev server asks again instead of replaying the error.
 */
const cache = new Map<string, Promise<unknown>>()

const once = <T>(key: string, load: () => Promise<T>): Promise<T> => {
  const memoise = import.meta.env.PROD
  const hit = memoise ? cache.get(key) : undefined
  if (hit) return hit as Promise<T>

  const pending = load().catch((error: unknown) => {
    cache.delete(key)
    throw error
  })

  if (memoise) cache.set(key, pending)
  return pending
}

const toImage = (image: ApiImage): ProductImage => ({
  src: image.url,
  width: image.width ?? undefined,
  height: image.height ?? undefined,
})

const toProduct = (product: ApiProduct): Product => ({
  slug: product.slug,
  model: product.model,
  price: product.price.amount,
  specs: product.specs,
  image: toImage(product.image),
  imageAlt: product.image.alt,
})

const fetchProducts = (query = '') =>
  once(`products${query}`, async () => (await read<Collection<ApiProduct>>(`/api/v1/products${query}`)).data)

const fetchCategories = () =>
  once('categories', async () => (await read<Collection<ApiCategory>>('/api/v1/categories')).data)

/** Detail page of a catalogue product. Derived so the route cannot drift. */
export const productHref = (slug: string) => `/equipos/${slug}`

/** Detail page of a product that lives under /otros-productos. */
export const otherProductHref = (product: Pick<OtherProduct, 'category' | 'slug'>) =>
  `/otros-productos/${product.category}/${product.slug}`

/** The laptop catalogue: every product in the `equipos` category. */
export const fetchEquipos = async (): Promise<Product[]> =>
  (await fetchProducts('?category=equipos')).map(toProduct)

/** Every product outside `equipos`, ready for the other-products pages. */
export const fetchOtherProducts = async (): Promise<OtherProduct[]> =>
  (await fetchProducts())
    .filter((product) => product.category !== 'equipos')
    .map((product) => ({ ...toProduct(product), category: product.category }))

/**
 * Categories that get their own /otros-productos landing page: everything the
 * API declares except `equipos`, which has its own page. Derived from data, so
 * a new category needs no code change.
 */
export const fetchOtherCategories = async (): Promise<OtherCategory[]> =>
  (await fetchCategories())
    .filter((category) => category.slug !== 'equipos')
    .map((category) => ({
      slug: category.slug,
      label: category.label,
      description: category.description ?? '',
    }))

/** One /otros-productos category by slug, with a clear failure when it is missing. */
export const fetchOtherCategory = async (slug: string): Promise<OtherCategory> => {
  const categories = await fetchOtherCategories()
  const category = categories.find((item) => item.slug === slug)

  if (!category) {
    throw new Error(`Unknown catalogue category "${slug}". Check GET /api/v1/categories.`)
  }

  return category
}

/** Home offers: the products the catalogue marks as on offer. */
export const fetchOffers = async (): Promise<Product[]> =>
  (await fetchProducts('?offer=true')).map(toProduct)
