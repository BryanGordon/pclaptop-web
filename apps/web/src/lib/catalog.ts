/**
 * Catalogue data layer: the only place the storefront knows where the catalogue
 * comes from. Pages and components consume the view models defined here, never
 * the API shapes.
 *
 * The catalogue pages render on demand, so this runs once per request and there
 * is deliberately no module-level cache: a warm server process would keep
 * serving the catalogue from before the last publish, and invalidating that copy
 * would need a second mechanism talking to the CDN. The page cache (24 h plus
 * the publish webhook) is the only cache in front of Sanity; the API keeps its
 * own short-lived buffer.
 */

import { API_URL } from './api-url'
import type { ProductTags } from '../data/filters'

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
  /**
   * Price the product is sold at right now. Only set when the editorial offer
   * is on and it is actually below `price`, so the display layer can show the
   * crossed-out `price` next to it without repeating the rule.
   */
  offerPrice?: number
  /**
   * Facet codes the catalog filters by, straight from the API. They are not
   * rendered: ProductCard turns them into data-* attributes for the filter
   * script.
   */
  tags?: ProductTags
  /** True only when the offer is actually shown, so the offer filter matches the price. */
  onOffer?: boolean
  specs: string[]
  image: ProductImage
  imageAlt: string
}

export interface CatalogProduct extends Product {
  /** Slug of the category the product belongs to, e.g. monitores. */
  category: string
}

/** A product outside `equipos`, ready for the other-products pages. */
export type OtherProduct = CatalogProduct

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

interface ApiTags {
  brand?: string
  cpu?: string
  gpuSeries?: string
  ram?: string
  storage?: string[]
}

interface ApiProduct {
  slug: string
  model: string
  category: string
  price: ApiPrice
  specs: string[]
  image: ApiImage
  tags?: ApiTags
  onOffer?: boolean
  offerPrice?: ApiPrice | null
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

const toImage = (image: ApiImage): ProductImage => ({
  src: image.url,
  width: image.width ?? undefined,
  height: image.height ?? undefined,
})

const toProduct = (product: ApiProduct): Product => {
  // An offer is shown only when the flag is on and the amount really is lower:
  // a stale price left behind after switching the offer off would otherwise
  // keep discounting a product the CMS no longer marks as on sale.
  const offerPrice = product.offerPrice?.amount
  const hasOffer = product.onOffer === true && offerPrice !== undefined && offerPrice < product.price.amount

  return {
    slug: product.slug,
    model: product.model,
    price: product.price.amount,
    ...(hasOffer ? { offerPrice, onOffer: true } : {}),
    ...(product.tags ? { tags: product.tags } : {}),
    specs: product.specs,
    image: toImage(product.image),
    imageAlt: product.image.alt,
  }
}

const fetchProducts = async (query = ''): Promise<ApiProduct[]> =>
  (await read<Collection<ApiProduct>>(`/api/v1/products${query}`)).data

const fetchCategories = async (): Promise<ApiCategory[]> =>
  (await read<Collection<ApiCategory>>('/api/v1/categories')).data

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
 * Accent- and case-insensitive form used only for matching. `ñ` becomes `n`
 * because nobody types the tilde in a search box, and "portatil" has to find
 * "Portátil" in the specs.
 */
const normalizeText = (value: string) =>
  value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()

/**
 * Free-text search over the whole catalogue: model, specs and category name.
 * Every word must appear, in any order, so "asus rog" and "rog asus" agree.
 * The match runs here because the API filters by declared facets, and a
 * substring search over a catalogue this size does not belong in the contract.
 */
export const searchProducts = async (query: string): Promise<CatalogProduct[]> => {
  const tokens = normalizeText(query).split(/\s+/).filter(Boolean)
  if (tokens.length === 0) return []

  const [products, categories] = await Promise.all([fetchProducts(), fetchCategories()])
  const categoryLabels = new Map(categories.map((category) => [category.slug, category.label]))

  return products
    .filter((product) => {
      const haystack = normalizeText(
        [product.model, ...product.specs, categoryLabels.get(product.category) ?? ''].join(' ')
      )
      return tokens.every((token) => haystack.includes(token))
    })
    .map((product) => ({ ...toProduct(product), category: product.category }))
}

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
