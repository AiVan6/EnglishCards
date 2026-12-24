// Session management.
//
// The access token (JWT, ~15 min) lives only in memory and is sent as "Authorization: Bearer".
// The refresh token is an HttpOnly cookie that only /api/auth/* receives; scripts never see it.
// On page load and before the access token expires, POST /api/auth/refresh rotates the cookie
// and returns a new access token.

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public retryAfter?: number,
  ) {
    super(message)
  }
}

export interface TokenResponse {
  access_token: string
  expires_in: number
  user_id: number
  is_new?: boolean
}

export type SessionStatus = 'active' | 'none' | 'offline'

let accessToken = ''
let expiresAt = 0
// The server already said there is no session: don't ask again on every navigation.
let signedOut = false
let inflight: Promise<SessionStatus> | null = null

// Refresh a bit early so a request never leaves with a token that expires on the way.
const EARLY_MS = 30_000

export function setTokens(t: TokenResponse) {
  accessToken = t.access_token
  expiresAt = Date.now() + t.expires_in * 1000
  signedOut = false
}

export function clearTokens() {
  accessToken = ''
  expiresAt = 0
}

export function hasFreshToken() {
  return accessToken !== '' && Date.now() < expiresAt - EARLY_MS
}

export function bearer(): string | undefined {
  return accessToken ? `Bearer ${accessToken}` : undefined
}

/** POST to an /api/auth endpoint (no access token, the refresh cookie is sent automatically). */
export async function authPost<T>(path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(`/api/auth${path}`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('Нет соединения с сервером. Проверьте интернет.', 0)
  }
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => null)
  if (!res.ok) throw new ApiError(data?.error ?? `Ошибка сервера (${res.status})`, res.status, data?.retry_after)
  return data as T
}

async function doRefresh(): Promise<SessionStatus> {
  try {
    setTokens(await authPost<TokenResponse>('/refresh'))
    return 'active'
  } catch (err) {
    if (err instanceof ApiError && (err.status === 401 || err.status === 403)) {
      clearTokens()
      signedOut = true
      return 'none'
    }
    return 'offline'
  }
}

/**
 * Gets a new access token. Concurrent calls share one request; across browser tabs the
 * Web Locks API serializes refreshes so two tabs never rotate the same cookie at once.
 */
export function refresh(): Promise<SessionStatus> {
  inflight ??= (async () => {
    try {
      if (navigator.locks) {
        return await navigator.locks.request('englishcards-refresh', doRefresh)
      }
      return await doRefresh()
    } finally {
      inflight = null
    }
  })()
  return inflight
}

/** Makes sure there is a usable access token (refreshing it if needed). */
export async function ensureSession(): Promise<SessionStatus> {
  if (hasFreshToken()) return 'active'
  if (signedOut) return 'none'
  return refresh()
}

let onExpired: () => void = () => {}

/** Called when the session can no longer be refreshed (logged out elsewhere, expired, revoked). */
export function setSessionExpiredHandler(cb: () => void) {
  onExpired = cb
}

export function sessionExpired() {
  clearTokens()
  onExpired()
}
