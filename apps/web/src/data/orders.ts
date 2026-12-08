/**
 * Orders shown on the account orders page.
 *
 * The auth and order endpoints are not built yet, so these are UI-first
 * examples that keep the page honest until the backend supplies real orders.
 * Products and prices mirror the catalogue.
 */
export interface OrderItem {
  name: string
  quantity: number
  /** Unit price in USD. */
  price: number
}

export interface Order {
  id: string
  /** Calendar date in ISO form, e.g. 2026-11-28. */
  date: string
  items: OrderItem[]
  paymentMethod: string
}

export const ORDERS: Order[] = [
  {
    id: 'PC-1042',
    date: '2026-11-28',
    items: [
      { name: 'Asus TUF A15', quantity: 1, price: 1450 },
      { name: 'Asus Vivobook 15', quantity: 1, price: 950 },
    ],
    paymentMethod: 'Transferencia bancaria',
  },
  {
    id: 'PC-1038',
    date: '2026-11-15',
    items: [{ name: 'Asus V16', quantity: 1, price: 1500 }],
    paymentMethod: 'Tarjeta de crédito',
  },
  {
    id: 'PC-1027',
    date: '2026-10-30',
    items: [
      { name: 'Asus ROG Strix G16', quantity: 1, price: 1650 },
      { name: 'Asus Vivobook 15', quantity: 2, price: 950 },
    ],
    paymentMethod: 'Transferencia bancaria',
  },
  {
    id: 'PC-1019',
    date: '2026-10-12',
    items: [{ name: 'HP Omen Max 16', quantity: 1, price: 3400 }],
    paymentMethod: 'Tarjeta de crédito',
  },
]
