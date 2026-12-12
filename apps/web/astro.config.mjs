// @ts-check
import { defineConfig } from 'astro/config'
import svelte from '@astrojs/svelte'
import netlify from '@astrojs/netlify'
import { cacheNetlify } from '@astrojs/netlify/cache'
import { createReadStream, existsSync, statSync } from 'node:fs'
import { cp } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

/**
 * Assets live in the monorepo root `media/` folder (single source of truth),
 * exposed through the `@media` alias instead of being duplicated in `src`.
 */
const mediaDir = fileURLToPath(new URL('../../media', import.meta.url))

/** @type {Record<string, string>} */
const mediaTypes = {
  '.avif': 'image/avif',
  '.jpeg': 'image/jpeg',
  '.jpg': 'image/jpeg',
  '.png': 'image/png',
  '.svg': 'image/svg+xml',
  '.webp': 'image/webp',
}

/**
 * The catalogue arrives from the API with root-relative picture URLs
 * (`/media/...`), so the storefront serves that folder itself: development gets
 * it from this middleware, the build copies it into the output (below). That
 * keeps the URL identical in both environments and independent of where the API
 * is hosted.
 *
 * The shapes below are the slice of the Vite dev server this plugin touches,
 * declared locally so the config does not need Vite as a dependency.
 *
 * @typedef {(request: import('node:http').IncomingMessage, response: import('node:http').ServerResponse, next: () => void) => void} MediaHandler
 * @typedef {{ middlewares: { use: (path: string, handler: MediaHandler) => void } }} DevServer
 */
const mediaInDev = {
  name: 'pcl-media-dev',
  configureServer (/** @type {DevServer} */ server) {
    server.middlewares.use('/media', (request, response, next) => {
      const pathname = decodeURIComponent((request.url ?? '/').split('?')[0])
      const file = path.join(mediaDir, pathname)

      if (!file.startsWith(mediaDir + path.sep) || !existsSync(file) || !statSync(file).isFile()) {
        next()
        return
      }

      response.setHeader(
        'Content-Type',
        mediaTypes[path.extname(file).toLowerCase()] ?? 'application/octet-stream'
      )
      createReadStream(file).pipe(response)
    })
  },
}

/** Copies the monorepo media folder into the build output. */
const mediaInBuild = {
  name: 'pcl-media-build',
  hooks: {
    /** @param {{ dir: URL, logger: import('astro').AstroIntegrationLogger }} context */
    'astro:build:done': async ({ dir, logger }) => {
      const target = fileURLToPath(new URL('media/', dir))
      await cp(mediaDir, target, { recursive: true })
      logger.info(`media copied to ${path.relative(process.cwd(), target)}`)
    },
  },
}

// https://astro.build/config
export default defineConfig({
  // Catalogue pages render on demand and are cached by Netlify's CDN; the rest
  // of the site opts back into prerendering with `export const prerender`.
  // A fully static build cannot show a CMS change without rebuilding, which is
  // exactly what this deployment must avoid.
  output: 'server',
  // No edge functions exist here (Astro middleware is bundled into the SSR
  // function), and the local edge-functions server needs Deno installed. Turn
  // its dev server off so `pnpm dev` runs without that dependency.
  adapter: netlify({
    devFeatures: { edgeFunctions: false, images: true, environmentVariables: false },
  }),
  cache: { provider: cacheNetlify() },
  integrations: [svelte(), mediaInBuild],
  vite: {
    plugins: [mediaInDev],
    resolve: {
      alias: {
        '@media': mediaDir,
      },
    },
  },
})
