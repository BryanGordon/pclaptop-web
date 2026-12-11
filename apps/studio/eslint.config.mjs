import studio from '@sanity/eslint-config-studio'

export default [
  ...studio,
  {
    // Node scripts (catalogue import) run outside the Studio bundle.
    files: ['scripts/**/*.mjs'],
    languageOptions: {
      globals: {
        process: 'readonly',
        console: 'readonly',
      },
    },
  },
]
