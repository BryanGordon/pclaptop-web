#!/usr/bin/env node
/**
 * Proves a running API still matches the contract.
 *
 *   pnpm --filter @pclaptop/contracts check
 *   PCL_API_URL=http://localhost:9000 pnpm --filter @pclaptop/contracts check
 *
 * Start the API first (`pnpm api`). This is what makes zod do real work before
 * the front-end consumes the API: every response is parsed with the same
 * schemas the client will use.
 */
import {
  categoryItemSchema,
  categoryListSchema,
  errorEnvelopeSchema,
  healthResponseSchema,
  newProductSchema,
  parseContract,
  productItemSchema,
  productListSchema,
  updateCategorySchema,
  updateProductSchema,
  type Category,
  type Product,
} from '../src/index.ts'

const baseUrl = (process.env.PCL_API_URL ?? 'http://localhost:8080').replace(/\/+$/, '')

let failures = 0

console.log(`Checking ${baseUrl} against @pclaptop/contracts`)

function pass(label: string, detail = '') {
  console.log(`  ok    ${label}${detail ? `  ${detail}` : ''}`)
}

function fail(label: string, detail: string) {
  failures += 1
  console.error(`  FAIL  ${label}  ${detail}`)
}

async function request(path: string, init?: RequestInit): Promise<{ status: number; body: unknown }> {
  const response = await fetch(`${baseUrl}${path}`, init)
  const text = await response.text()
  let body: unknown = text
  try {
    body = JSON.parse(text)
  } catch {
    // Keep the raw text so the failure message shows what arrived.
  }
  return { status: response.status, body }
}

function check(label: string, fn: () => Promise<string>) {
  return fn().then(
    (detail) => pass(label, detail),
    (error: unknown) => fail(label, error instanceof Error ? error.message : String(error)),
  )
}

async function main() {
  const health = await request('/healthz')
  await check('/healthz', async () => {
    if (health.status !== 200) throw new Error(`expected 200, got ${health.status}`)
    parseContract(healthResponseSchema, health.body, '/healthz')
    return '200, {status:"ok"}'
  })

  const productsPage = await request('/api/v1/products')
  let products: Product[] = []
  await check('/api/v1/products', async () => {
    if (productsPage.status !== 200) throw new Error(`expected 200, got ${productsPage.status}`)
    products = parseContract(productListSchema, productsPage.body, '/api/v1/products').data
    return `${products.length} item(s)`
  })

  const categoriesPage = await request('/api/v1/categories')
  let categories: Category[] = []
  await check('/api/v1/categories', async () => {
    if (categoriesPage.status !== 200) throw new Error(`expected 200, got ${categoriesPage.status}`)
    categories = parseContract(categoryListSchema, categoriesPage.body, '/api/v1/categories').data
    return `${categories.length} item(s)`
  })

  if (products.length > 0) {
    const first = products[0]!
    const item = await request(`/api/v1/products/${first.slug}`)
    await check(`/api/v1/products/{slug}`, async () => {
      if (item.status !== 200) throw new Error(`expected 200, got ${item.status}`)
      const parsed = parseContract(productItemSchema, item.body, '/api/v1/products/{slug}')
      if (parsed.data.slug !== first.slug) {
        throw new Error(`asked for ${first.slug}, got ${parsed.data.slug}`)
      }
      return `slug=${first.slug}`
    })

    const declared = new Set(categories.map((category) => category.slug))
    await check('referential integrity', async () => {
      const orphans = products.filter((product) => !declared.has(product.category))
      if (orphans.length > 0) {
        throw new Error(`${orphans.length} product(s) point at an undeclared category: ${orphans.map((p) => p.slug).join(', ')}`)
      }
      return 'every product points at a declared category'
    })
  } else {
    console.log('  ok    single-item checks  skipped (catalogue is empty)')
  }

  if (categories.length > 0) {
    const first = categories[0]!
    const item = await request(`/api/v1/categories/${first.slug}`)
    await check('/api/v1/categories/{slug}', async () => {
      if (item.status !== 200) throw new Error(`expected 200, got ${item.status}`)
      parseContract(categoryItemSchema, item.body, '/api/v1/categories/{slug}')
      return `slug=${first.slug}`
    })
  }

  const missing = await request('/api/v1/products/__contract-probe__')
  await check('unknown product answers 404', async () => {
    if (missing.status !== 404) throw new Error(`expected 404, got ${missing.status}`)
    const parsed = parseContract(errorEnvelopeSchema, missing.body, '404 envelope')
    if (parsed.error.code !== 'not_found') throw new Error(`expected code not_found, got ${parsed.error.code}`)
    return '404 not_found'
  })

  const wrongMethod = await request('/api/v1/products', { method: 'PUT' })
  await check('wrong method answers 405', async () => {
    if (wrongMethod.status !== 405) throw new Error(`expected 405, got ${wrongMethod.status}`)
    const parsed = parseContract(errorEnvelopeSchema, wrongMethod.body, '405 envelope')
    if (parsed.error.code !== 'method_not_allowed') {
      throw new Error(`expected code method_not_allowed, got ${parsed.error.code}`)
    }
    return '405 method_not_allowed'
  })

  // The write probes stop before the store: no body and an empty document both
  // fail validation, so running the check never edits the catalogue.
  const notJson = await request('/api/v1/products', { method: 'POST' })
  await check('a create without a JSON body answers 415', async () => {
    if (notJson.status !== 415) throw new Error(`expected 415, got ${notJson.status}`)
    const parsed = parseContract(errorEnvelopeSchema, notJson.body, '415 envelope')
    if (parsed.error.code !== 'unsupported_media_type') {
      throw new Error(`expected code unsupported_media_type, got ${parsed.error.code}`)
    }
    return '415 unsupported_media_type'
  })

  const invalidCreate = await request('/api/v1/products', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({}),
  })
  await check('an invalid create body answers 400', async () => {
    if (invalidCreate.status !== 400) throw new Error(`expected 400, got ${invalidCreate.status}`)
    const parsed = parseContract(errorEnvelopeSchema, invalidCreate.body, '400 envelope')
    if (parsed.error.code !== 'invalid_body') {
      throw new Error(`expected code invalid_body, got ${parsed.error.code}`)
    }
    return '400 invalid_body'
  })

  await check('the create contract accepts a minimal product', async () => {
    parseContract(
      newProductSchema,
      {
        slug: 'contract-probe',
        model: 'Contract probe',
        category: 'equipos',
        price: { amount: 1, currency: 'USD' },
        specs: ['probe'],
        image: { url: '/media/contrato/probe.webp', alt: 'Contract probe' },
      },
      'newProductSchema',
    )
    return 'newProductSchema satisfied'
  })

  // PATCH probes stop before the store: a valid body on a slug that does not
  // exist is a 404, and an empty body fails validation, so the catalogue is
  // never edited by this check.
  const missingPatch = await request('/api/v1/products/__contract-probe__', {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ model: 'Contract probe' }),
  })
  await check('an update of an unknown product answers 404', async () => {
    if (missingPatch.status !== 404) throw new Error(`expected 404, got ${missingPatch.status}`)
    const parsed = parseContract(errorEnvelopeSchema, missingPatch.body, '404 envelope')
    if (parsed.error.code !== 'not_found') throw new Error(`expected code not_found, got ${parsed.error.code}`)
    return '404 not_found'
  })

  const invalidPatch = await request('/api/v1/products/__contract-probe__', {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({}),
  })
  await check('an empty update body answers 400', async () => {
    if (invalidPatch.status !== 400) throw new Error(`expected 400, got ${invalidPatch.status}`)
    const parsed = parseContract(errorEnvelopeSchema, invalidPatch.body, '400 envelope')
    if (parsed.error.code !== 'invalid_body') throw new Error(`expected code invalid_body, got ${parsed.error.code}`)
    return '400 invalid_body'
  })

  const patchWithoutBody = await request('/api/v1/products/__contract-probe__', { method: 'PATCH' })
  await check('an update without a JSON body answers 415', async () => {
    if (patchWithoutBody.status !== 415) throw new Error(`expected 415, got ${patchWithoutBody.status}`)
    const parsed = parseContract(errorEnvelopeSchema, patchWithoutBody.body, '415 envelope')
    if (parsed.error.code !== 'unsupported_media_type') {
      throw new Error(`expected code unsupported_media_type, got ${parsed.error.code}`)
    }
    return '415 unsupported_media_type'
  })

  await check('the update contract accepts a partial product', async () => {
    parseContract(updateProductSchema, { model: 'Contract probe' }, 'updateProductSchema')
    parseContract(updateProductSchema, { price: { amount: 1 } }, 'updateProductSchema')
    parseContract(updateProductSchema, { tags: null, offerPrice: null }, 'updateProductSchema')
    return 'updateProductSchema satisfied'
  })

  await check('the update contract rejects the immutable fields', async () => {
    const forbidden = [
      { label: 'slug', value: { slug: 'other' } },
      { label: 'price.currency', value: { price: { amount: 1, currency: 'USD' } } },
      { label: 'createdAt', value: { createdAt: '2026-01-01T00:00:00Z' } },
      { label: 'image.width', value: { image: { url: '/media/x.webp', alt: 'X', width: 800 } } },
    ]
    for (const { label, value } of forbidden) {
      if (updateProductSchema.safeParse(value).success) {
        throw new Error(`updateProductSchema accepted the immutable ${label}`)
      }
    }
    return 'slug, currency, createdAt and dimensions are rejected'
  })

  await check('the category update contract accepts a partial category', async () => {
    parseContract(updateCategorySchema, { label: 'Contract probe' }, 'updateCategorySchema')
    parseContract(updateCategorySchema, { description: '', image: null }, 'updateCategorySchema')
    if (updateCategorySchema.safeParse({ slug: 'other' }).success) {
      throw new Error('updateCategorySchema accepted the immutable slug')
    }
    return 'updateCategorySchema satisfied'
  })

  console.log(failures === 0 ? '\nContract satisfied.' : `\n${failures} check(s) failed.`)
  process.exitCode = failures === 0 ? 0 : 1
}

main().catch((error: unknown) => {
  console.error(`\nCould not reach ${baseUrl}. Start the API with "pnpm api" first.`)
  console.error(error instanceof Error ? error.message : error)
  process.exitCode = 1
})
