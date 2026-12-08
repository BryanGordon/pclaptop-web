const priceFormatter = new Intl.NumberFormat('es-EC', {
  style: 'currency',
  currency: 'USD',
  maximumFractionDigits: 0,
})

const dateFormatter = new Intl.DateTimeFormat('es-EC', {
  day: '2-digit',
  month: 'short',
  year: 'numeric',
})

/** Catalog price in USD without decimals, e.g. 1450 -> "$1.450". */
export const formatPrice = (value: number) => priceFormatter.format(value)

/** Calendar date in Spanish, e.g. "2026-11-28" -> "28 nov 2026". */
export const formatDate = (value: string) => dateFormatter.format(new Date(`${value}T12:00:00`))
