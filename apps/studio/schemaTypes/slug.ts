export const SLUG_PATTERN = /^[a-z0-9]+(?:-[a-z0-9]+)*$/

export const firstInvalidSlug = (values: unknown[] | undefined): string | undefined => {
  for (const value of values ?? []) {
    if (typeof value !== 'string' || !SLUG_PATTERN.test(value)) {
      return String(value)
    }
  }
  return undefined
}
