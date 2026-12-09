export interface CartItem {
  href: string
  model: string
  price: number
  image: string
  imageAlt: string
  quantity: number
}

export const CART_STORAGE_KEY = 'pclaptop-cart-v1'
export const CART_UPDATED_EVENT = 'pclaptop:cart-updated'

const isFiniteNumber = (value: unknown): value is number =>
  typeof value === 'number' && Number.isFinite(value)

const normalizeItem = (value: unknown): CartItem | null => {
  if (typeof value !== 'object' || value === null) return null

  const item = value as Record<string, unknown>

  if (
    typeof item.href !== 'string' ||
    item.href.length === 0 ||
    typeof item.model !== 'string' ||
    item.model.length === 0 ||
    !isFiniteNumber(item.price) ||
    item.price < 0 ||
    typeof item.image !== 'string' ||
    item.image.length === 0 ||
    typeof item.imageAlt !== 'string' ||
    !isFiniteNumber(item.quantity)
  ) {
    return null
  }

  return {
    href: item.href,
    model: item.model,
    price: item.price,
    image: item.image,
    imageAlt: item.imageAlt,
    quantity: Math.max(1, Math.floor(item.quantity)),
  }
}

/** Reads and sanitizes the cart; never throws on malformed storage. */
export const readCart = (): CartItem[] => {
  if (typeof window === 'undefined') return []

  try {
    const raw = window.localStorage.getItem(CART_STORAGE_KEY)
    if (!raw) return []

    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []

    const items = parsed
      .map(normalizeItem)
      .filter((item): item is CartItem => item !== null)

    return items.reduce<CartItem[]>((cart, item) => {
      const existing = cart.find((entry) => entry.href === item.href)
      if (existing) {
        existing.quantity += item.quantity
      } else {
        cart.push(item)
      }
      return cart
    }, [])
  } catch {
    return []
  }
}

const persist = (items: CartItem[]): CartItem[] => {
  if (typeof window === 'undefined') return items

  try {
    window.localStorage.setItem(CART_STORAGE_KEY, JSON.stringify(items))
  } catch {
    // Private mode or a full quota: keep the in-page update working.
  }

  window.dispatchEvent(new CustomEvent<CartItem[]>(CART_UPDATED_EVENT, { detail: items }))

  return items
}

/** Adds a product, merging quantities when the same product is already in the cart. */
export const addToCart = (product: Omit<CartItem, 'quantity'>, quantity = 1): CartItem[] => {
  const amount = Math.max(1, Math.floor(quantity))
  const items = readCart()
  const existing = items.find((item) => item.href === product.href)

  if (existing) {
    existing.quantity += amount
  } else {
    items.push({ ...product, quantity: amount })
  }

  return persist(items)
}

export const setCartItemQuantity = (href: string, quantity: number): CartItem[] => {
  const amount = Math.max(1, Math.floor(quantity))
  const items = readCart().map((item) =>
    item.href === href ? { ...item, quantity: amount } : item
  )

  return persist(items)
}

export const removeCartItem = (href: string): CartItem[] =>
  persist(readCart().filter((item) => item.href !== href))

/** Removes the stored cart entirely after a successful purchase. */
export const clearCart = (): CartItem[] => {
  if (typeof window === 'undefined') return []

  try {
    window.localStorage.removeItem(CART_STORAGE_KEY)
  } catch {
    // Storage unavailable: nothing to remove.
  }

  window.dispatchEvent(new CustomEvent<CartItem[]>(CART_UPDATED_EVENT, { detail: [] }))

  return []
}

/** Badge count: total units, so two of the same product reads as 2. */
export const cartCount = (items: CartItem[] = readCart()): number =>
  items.reduce((total, item) => total + item.quantity, 0)
