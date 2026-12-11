/**
 * One-off catalogue import: `apps/api/data/*.json` -> Sanity Content Lake.
 *
 * The API keeps reading the JSON files for now; this script only copies the
 * information into Sanity so the Studio has real content to work with.
 *
 * Usage, from the repo root, with a token that can write the dataset:
 *
 *   SANITY_AUTH_TOKEN=<token> pnpm --filter @pclaptop/studio import:catalog
 *
 * Every document gets a deterministic `_id` and is written with
 * `createOrReplace`, so re-running the script converges instead of
 * duplicating. Image assets are uploaded once per file; Sanity deduplicates
 * identical content on its side as well.
 */
import fs from 'node:fs'
import path from 'node:path'
import {fileURLToPath} from 'node:url'
import {createClient} from '@sanity/client'

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(scriptDir, '../../..')
const dataDir = path.join(repoRoot, 'apps/api/data')

// Same project and dataset as `sanity.config.ts`.
const projectId = process.env.SANITY_PROJECT_ID ?? '8egd5wh9'
const dataset = process.env.SANITY_DATASET ?? 'production'

const token = process.env.SANITY_AUTH_TOKEN
if (!token) {
  console.error(
    'Missing SANITY_AUTH_TOKEN. Create a write token in sanity.io/manage and pass it as an environment variable.',
  )
  process.exit(1)
}

const client = createClient({projectId, dataset, apiVersion: '2024-10-01', token, useCdn: false})

const readJson = (name) => JSON.parse(fs.readFileSync(path.join(dataDir, name), 'utf8'))

const warnings = []
const assetIds = new Map()

/** Resolves a `/media/...` URL to a real file inside the repo, or undefined. */
const localFileFor = (url) => {
  if (typeof url !== 'string' || !url.startsWith('/')) return undefined
  const absolute = path.resolve(repoRoot, url.slice(1))
  if (!absolute.startsWith(repoRoot + path.sep)) return undefined
  return fs.existsSync(absolute) ? absolute : undefined
}

const uploadImage = async (absolute) => {
  const cached = assetIds.get(absolute)
  if (cached) return cached
  const asset = await client.assets.upload('image', fs.createReadStream(absolute), {
    filename: path.basename(absolute),
  })
  assetIds.set(absolute, asset._id)
  return asset._id
}

const vocabularyDocument = (filters) => ({
  _id: 'filterVocabulary',
  _type: 'filterVocabulary',
  brand: filters.brand ?? [],
  cpu: filters.cpu ?? [],
  gpuSeries: filters.gpuSeries ?? [],
  ram: filters.ram ?? [],
  storage: filters.storage ?? [],
})

const categoryDocument = (category) => {
  const document = {
    _id: `category-${category.slug}`,
    _type: 'category',
    label: category.label,
    slug: {_type: 'slug', current: category.slug},
  }
  if (category.description) document.description = category.description
  return document
}

const productDocument = async (product) => {
  const document = {
    _id: `product-${product.slug}`,
    _type: 'product',
    model: product.model,
    slug: {_type: 'slug', current: product.slug},
    category: {_type: 'reference', _ref: `category-${product.category}`},
    price: product.price,
    specs: product.specs,
    createdAt: product.createdAt,
    onOffer: product.onOffer ?? false,
  }

  if (product.offerPrice) document.offerPrice = product.offerPrice
  if (product.onOffer && !product.offerPrice) {
    warnings.push(
      `product ${product.slug}: onOffer is true without offerPrice, so the Studio will show a validation error`,
    )
  }

  const absolute = localFileFor(product.image?.url)
  if (absolute) {
    document.image = {
      _type: 'image',
      asset: {_type: 'reference', _ref: await uploadImage(absolute)},
      alt: product.image.alt,
    }
  } else {
    warnings.push(
      `product ${product.slug}: image "${product.image?.url}" is not a file under media/, imported without an image`,
    )
  }

  if (product.tags) document.tags = product.tags

  return document
}

const main = async () => {
  const categories = readJson('categories.json')
  const products = readJson('products.json')
  const filters = readJson('filters.json')

  const categorySlugs = new Set(categories.map((category) => category.slug))
  for (const product of products) {
    if (!categorySlugs.has(product.category)) {
      warnings.push(`product ${product.slug}: category "${product.category}" does not exist`)
    }
  }

  await client.createOrReplace(vocabularyDocument(filters))
  console.log('✓ filterVocabulary')

  for (const category of categories) {
    await client.createOrReplace(categoryDocument(category))
    console.log(`✓ category ${category.slug}`)
  }

  for (const product of products) {
    await client.createOrReplace(await productDocument(product))
    console.log(`✓ product ${product.slug}`)
  }

  const counts = await client.fetch(`{
    "products": count(*[_type == "product"]),
    "categories": count(*[_type == "category"]),
    "vocabulary": count(*[_type == "filterVocabulary"]),
    "withImage": count(*[_type == "product" && defined(image.asset)])
  }`)

  console.log('\nDataset now holds:', counts)

  if (warnings.length > 0) {
    console.log(`\n${warnings.length} warning(s):`)
    for (const warning of warnings) console.log(`- ${warning}`)
  }
}

main().catch((error) => {
  console.error(`\nImport failed: ${error.message}`)
  process.exit(1)
})
