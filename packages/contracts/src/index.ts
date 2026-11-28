import { z } from 'zod'

import { categorySchema, productSchema } from './generated.ts'
import { errorEnvelopeSchema, healthSchema, itemEnvelope, listEnvelope } from './envelopes.ts'

export * from './generated.ts'
export * from './envelopes.ts'

/**
 * Response schemas, one per endpoint the API exposes. Use these to parse a
 * response at the boundary: `parseContract(productListSchema, json)`.
 */
export const healthResponseSchema = healthSchema

export const productListSchema = listEnvelope(productSchema)
export const productItemSchema = itemEnvelope(productSchema)
export const categoryListSchema = listEnvelope(categorySchema)
export const categoryItemSchema = itemEnvelope(categorySchema)

export type ProductList = z.infer<typeof productListSchema>
export type ProductItem = z.infer<typeof productItemSchema>
export type CategoryList = z.infer<typeof categoryListSchema>
export type CategoryItem = z.infer<typeof categoryItemSchema>
export type HealthResponse = z.infer<typeof healthResponseSchema>

/** Thrown when a payload does not match the contract. */
export class ContractError extends Error {
  readonly label: string
  readonly issues: string[]

  constructor(label: string, issues: string[]) {
    super(`${label} does not match the contract:\n${issues.map((issue) => `  - ${issue}`).join('\n')}`)
    this.name = 'ContractError'
    this.label = label
    this.issues = issues
  }
}

/** Turns zod issues into `path: message` lines that point at the offending field. */
export function formatIssues(error: z.ZodError): string[] {
  return error.issues.map((issue) => {
    const path = issue.path.length > 0 ? issue.path.map(String).join('.') : '<root>'
    return `${path}: ${issue.message}`
  })
}

/**
 * Parses a payload or throws a ContractError naming the offending field. This is
 * the only way clients should read an API response: a shape change fails loudly
 * instead of producing `undefined` deep inside a component.
 */
export function parseContract<T extends z.ZodType>(schema: T, value: unknown, label = 'payload'): z.infer<T> {
  const result = schema.safeParse(value)
  if (!result.success) {
    throw new ContractError(label, formatIssues(result.error))
  }
  return result.data
}

/** Re-exported so clients do not need a second dependency for error payloads. */
export { errorEnvelopeSchema }
