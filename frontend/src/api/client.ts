import { ApiError, authPost, bearer, ensureSession, refresh, sessionExpired, type TokenResponse } from '../auth/session'
import type { Me, NextCard, NotificationSlot, StudyMode, Word, WordInput } from './types'

export { ApiError }

const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone

async function send(method: string, path: string, body?: unknown): Promise<Response> {
  const headers: Record<string, string> = { 'X-Timezone': timezone }
  const auth = bearer()
  if (auth) headers.Authorization = auth
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  try {
    return await fetch(`/api${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('Нет соединения с сервером. Проверьте интернет.', 0)
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  await ensureSession()
  let res = await send(method, path, body)

  // The access token expired or was rejected: refresh once and retry.
  if (res.status === 401) {
    const status = await refresh()
    if (status === 'none') {
      sessionExpired()
      throw new ApiError('Сессия истекла. Войдите снова.', 401)
    }
    if (status === 'offline') throw new ApiError('Нет соединения с сервером. Проверьте интернет.', 0)
    res = await send(method, path, body)
  }

  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    if (res.status === 401) sessionExpired()
    throw new ApiError(data?.error ?? `Ошибка сервера (${res.status})`, res.status)
  }
  return data as T
}

export const authApi = {
  /** `login` may also be the e-mail. */
  login: (login: string, password: string) => authPost<TokenResponse>('/login', { login, password }),
  register: (input: { name: string; login: string; email: string; password: string }) =>
    authPost<TokenResponse>('/register', input),
  logout: () => authPost<void>('/logout'),
  /** Data from the Telegram Login Widget redirect. */
  telegram: (data: Record<string, string>) => authPost<TokenResponse>('/telegram', data),
}

export const api = {
  me: () => request<Me>('GET', '/me'),
  updateSettings: (
    patch: Partial<{ name: string; daily_new_limit: number; notify_enabled: boolean; timezone: string }>,
  ) => request<Me>('PATCH', '/me/settings', patch),
  updateNotifications: (slots: NotificationSlot[]) => request<Me>('PUT', '/me/notifications', { slots }),

  words: () => request<Word[]>('GET', '/words'),
  createWord: (input: WordInput) => request<Word>('POST', '/words', input),
  updateWord: (id: number, input: WordInput) => request<Word>('PUT', `/words/${id}`, input),
  deleteWord: (id: number) => request<void>('DELETE', `/words/${id}`),
  setIncluded: (payload: { ids?: number[]; all?: boolean; included: boolean }) =>
    request<void>('PUT', '/words/included', payload),

  nextCard: (exclude?: number) => request<NextCard>('GET', `/study/next${exclude ? `?exclude=${exclude}` : ''}`),
  answer: (payload: { word_id: number; mode: StudyMode; known: boolean; answer_id: string }) =>
    request<NextCard>('POST', '/study/answer', payload),

  pushKey: () => request<{ public_key: string }>('GET', '/push/key'),
  pushSubscribe: (sub: PushSubscriptionJSON) => request<void>('POST', '/push/subscriptions', sub),
  pushUnsubscribe: (endpoint: string) => request<void>('DELETE', '/push/subscriptions', { endpoint }),
  pushTest: () => request<void>('POST', '/push/test'),
}
