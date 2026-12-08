/**
 * Catalog filter vocabulary.
 *
 * The values mirror the facets declared in the API (`apps/api/data/filters.json`;
 * brand, cpu, gpuSeries, ram and storage). The labels are presentation-only and
 * live in the front. Unknown values are still rendered, title-cased, so adding a
 * new tag to the product data does not require editing this file.
 *
 * Temporary: the front owns this vocabulary and the product tags while the
 * catalog is static. When the catalog reads from the API, remove this module and
 * the product tags/offer flags, and build the groups from the API response.
 */

export interface ProductTags {
  brand?: string
  cpu?: string
  gpuSeries?: string
  ram?: string
  storage?: string[]
}

export interface FilterableProduct {
  price: number
  tags?: ProductTags
  onOffer?: boolean
}

export type FilterFacetKey = 'brand' | 'cpu' | 'gpuSeries' | 'ram' | 'storage'

export interface FilterOption {
  value: string
  label: string
  count: number
}

export interface FilterGroup {
  key: FilterFacetKey
  label: string
  options: FilterOption[]
}

interface FacetDefinition {
  key: FilterFacetKey
  label: string
  order: string[]
  labels: Record<string, string>
}

const FACETS: FacetDefinition[] = [
  {
    key: 'brand',
    label: 'Marca',
    order: ['asus', 'hp', 'alienware', 'gigabyte', 'indurama', 'intel', 'brother', 'epson', 'dell'],
    labels: {
      asus: 'Asus',
      hp: 'HP',
      alienware: 'Alienware',
      gigabyte: 'Gigabyte',
      indurama: 'Indurama',
      intel: 'Intel',
      brother: 'Brother',
      epson: 'Epson',
      dell: 'Dell',
    },
  },
  {
    key: 'cpu',
    label: 'Procesador',
    order: ['intel', 'amd'],
    labels: { intel: 'Intel', amd: 'AMD' },
  },
  {
    key: 'gpuSeries',
    label: 'Serie de GPU',
    order: ['20', '30', '40', '50'],
    labels: { 20: 'RTX 20', 30: 'RTX 30', 40: 'RTX 40', 50: 'RTX 50' },
  },
  {
    key: 'ram',
    label: 'Memoria RAM',
    order: ['8', '16', '32', '64'],
    labels: { 8: '8 GB', 16: '16 GB', 32: '32 GB', 64: '64 GB' },
  },
  {
    key: 'storage',
    label: 'Almacenamiento',
    order: ['256gb', '512gb', '1tb', 'over-1tb'],
    labels: {
      '256gb': '256 GB',
      '512gb': '512 GB',
      '1tb': '1 TB',
      'over-1tb': 'Más de 1 TB',
    },
  },
]

function compareValues (a: string, b: string, order: string[]): number {
  const indexA = order.indexOf(a)
  const indexB = order.indexOf(b)

  if (indexA !== -1 && indexB !== -1) return indexA - indexB
  if (indexA !== -1) return -1
  if (indexB !== -1) return 1

  return a.localeCompare(b, 'es')
}

function formatValue (value: string): string {
  return value
    .split('-')
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}

/**
 * Builds one group per facet, keeping only the options present in the products
 * of the current page. A monitor page therefore shows Marca and Precio, while a
 * laptop page also shows Procesador, Serie de GPU, Memoria RAM and Almacenamiento.
 */
export function buildFilterGroups (products: FilterableProduct[]): FilterGroup[] {
  return FACETS.map((facet) => {
    const counts = new Map<string, number>()

    for (const product of products) {
      const raw = product.tags?.[facet.key]
      const values = Array.isArray(raw) ? raw : raw ? [raw] : []

      for (const value of new Set(values)) {
        counts.set(value, (counts.get(value) ?? 0) + 1)
      }
    }

    const options = [...counts.entries()]
      .sort(([a], [b]) => compareValues(a, b, facet.order))
      .map(([value, count]) => ({
        value,
        label: facet.labels[value] ?? formatValue(value),
        count,
      }))

    return { key: facet.key, label: facet.label, options }
  }).filter((group) => group.options.length > 0)
}
