/**
 * Invoices shown on the account invoices page.
 *
 * The invoice endpoints are not built yet, so these examples derive from the
 * mock orders to keep dates, payment methods and paid amounts consistent with
 * the orders page.
 */
import { ORDERS, type Order } from './orders'

export interface Invoice {
  /** Invoice number shown to the customer, e.g. FAC-1042. */
  number: string
  orderId: string
  /** Calendar date in ISO form, e.g. 2026-11-28. */
  date: string
  /** Total paid in USD. */
  amount: number
  paymentMethod: string
}

const orderTotal = (order: Order) =>
  order.items.reduce((total, item) => total + item.price * item.quantity, 0)

export const INVOICES: Invoice[] = ORDERS.map((order) => ({
  number: `FAC-${order.id.replace('PC-', '')}`,
  orderId: order.id,
  date: order.date,
  amount: orderTotal(order),
  paymentMethod: order.paymentMethod,
}))
