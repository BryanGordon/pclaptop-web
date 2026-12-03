import { z } from 'zod'

/**
 * The four response shapes the API uses, and the health probe.
 *
 *   { "data": [ ... ], "meta": { "count": 2 } }      list
 *   { "data": { ... } }                              single item
 *   { "error": { "code": "...", "message": "..." } } failure
 *   { "status": "ok" }                               /healthz
 *
 * The list envelope also asserts that `meta.count` matches the array: a
 * mismatch means the server and the contract disagree, and a client should
 * never have to guess which one to trust.
 */

export function listEnvelope<T extends z.ZodType>(item: T) {
  return z
    .object({
      data: z.array(item),
      meta: z.object({ count: z.number().int().nonnegative() }),
    })
    .refine((value) => value.meta.count === value.data.length, {
      message: 'meta.count must match the number of items in data',
      path: ['meta', 'count'],
    })
}

export function itemEnvelope<T extends z.ZodType>(item: T) {
  return z.object({ data: item })
}

/**
 * Error codes the API may answer with. Clients switch on these, never on the
 * text. The list mirrors the constants in apps/api/internal/httpapi/respond.go;
 * a code the API can send that is missing here makes a valid error response fail
 * the contract.
 */
export const errorCodeSchema = z.enum([
  'invalid_query',
  'invalid_body',
  'not_found',
  'method_not_allowed',
  'conflict',
  'payload_too_large',
  'unsupported_media_type',
  'internal',
])

export const errorEnvelopeSchema = z.object({
  error: z.object({
    code: errorCodeSchema,
    message: z.string().min(1),
  }),
})

export const healthSchema = z.object({ status: z.literal('ok') })

export type ErrorCode = z.infer<typeof errorCodeSchema>
export type ErrorEnvelope = z.infer<typeof errorEnvelopeSchema>
export type Health = z.infer<typeof healthSchema>
