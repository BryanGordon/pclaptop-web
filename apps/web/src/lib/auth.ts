export interface AuthUser {
  id: string
  email: string
}

export class AuthError extends Error {
  constructor (message: string) {
    super(message)
    this.name = 'AuthError'
  }
}

const configuredApiBase = import.meta.env.PUBLIC_API_BASE_URL as string | undefined

/** Browser-facing API base. Override it at build time with PUBLIC_API_BASE_URL. */
export const API_BASE_URL = (
  configuredApiBase && configuredApiBase.trim() !== ''
    ? configuredApiBase
    : 'http://localhost:8080'
).replace(/\/+$/, '')

const readUser = (payload: unknown): AuthUser | null => {
  if (typeof payload !== 'object' || payload === null) return null

  const data = (payload as { data?: unknown }).data
  if (typeof data !== 'object' || data === null) return null

  const user = data as { id?: unknown; email?: unknown }
  if (typeof user.id !== 'string' || typeof user.email !== 'string') return null

  return { id: user.id, email: user.email }
}

/**
 * Asks the API who the current cookie belongs to. A 401 is a normal "no
 * session" answer; anything else that fails is an infrastructure error the
 * caller should treat as unauthenticated and surface its own message for.
 */
export const fetchSession = async (): Promise<AuthUser | null> => {
  const response = await fetch(`${API_BASE_URL}/api/v1/auth/me`, {
    credentials: 'include',
    headers: { Accept: 'application/json' },
  })

  if (response.status === 401) return null
  if (!response.ok) throw new AuthError(`La sesión no se pudo comprobar (${response.status}).`)

  const payload: unknown = await response.json()
  return readUser(payload)
}

const loginErrorMessage = (status: number): string => {
  switch (status) {
    case 400:
      return 'Revisa el correo y la contraseña.'
    case 401:
      return 'Correo o contraseña incorrectos.'
    case 503:
      return 'El inicio de sesión no está disponible ahora mismo.'
    default:
      return 'No se pudo iniciar sesión. Inténtalo de nuevo.'
  }
}

export const loginWithPassword = async (
  email: string,
  password: string
): Promise<AuthUser> => {
  let response: Response

  try {
    response = await fetch(`${API_BASE_URL}/api/v1/auth/login`, {
      method: 'POST',
      credentials: 'include',
      headers: {
        Accept: 'application/json',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ email, password }),
    })
  } catch {
    throw new AuthError('No se pudo conectar con el servidor. Inténtalo de nuevo.')
  }

  if (!response.ok) throw new AuthError(loginErrorMessage(response.status))

  const payload: unknown = await response.json().catch(() => null)
  const user = readUser(payload)
  if (!user) throw new AuthError('El servidor devolvió una sesión inválida.')

  return user
}

export const logout = async (): Promise<void> => {
  let response: Response

  try {
    response = await fetch(`${API_BASE_URL}/api/v1/auth/logout`, {
      method: 'POST',
      credentials: 'include',
    })
  } catch {
    throw new AuthError('No se pudo conectar con el servidor.')
  }

  if (!response.ok) {
    throw new AuthError('No se pudo cerrar la sesión. Inténtalo de nuevo.')
  }
}

export const isAccountPath = (pathname: string): boolean =>
  pathname === '/cuenta' || pathname.startsWith('/cuenta/')

/**
 * Keeps `next` on this origin. A protocol-relative URL or a backslash would let
 * a crafted link send the user somewhere else after login.
 */
export const safeNextPath = (value: string | null | undefined): string => {
  if (!value) return '/cuenta'
  if (!value.startsWith('/') || value.startsWith('//') || value.includes('\\')) {
    return '/cuenta'
  }
  // Browsers strip tabs and newlines before parsing a URL, which can turn a
  // harmless-looking path into a protocol-relative one. Reject controls and
  // raw whitespace instead of letting the parser reinterpret them.
  if (/\s/.test(value)) return '/cuenta'
  const hasControl = Array.from(value).some((char) => {
    const code = char.codePointAt(0) ?? 0
    return code <= 0x1f || code === 0x7f
  })
  if (hasControl) return '/cuenta'
  return value
}

export const redirectToLogin = (
  nextPath = `${window.location.pathname}${window.location.search}`
): void => {
  const next = safeNextPath(nextPath)
  window.location.replace(`/login?next=${encodeURIComponent(next)}`)
}

/** Client-side guard for every /cuenta page. The API remains the authority. */
export const guardAccountPage = async (): Promise<void> => {
  if (typeof window === 'undefined' || !isAccountPath(window.location.pathname)) return

  let user: AuthUser | null = null
  try {
    user = await fetchSession()
  } catch {
    user = null
  }

  if (!user) redirectToLogin()
}
