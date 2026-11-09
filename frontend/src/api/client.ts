import { initData } from '../telegram'
import type { Me, NextCard, NotificationSlot, StudyMode, Word, WordInput } from './types'

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message)
  }
}

const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { 'X-Timezone': timezone }
  if (initData) headers.Authorization = `tma ${initData}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'

  let res: Response
  try {
    res = await fetch(`/api${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('Нет соединения с сервером. Проверьте интернет.', 0)
  }

  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    throw new ApiError(data?.error ?? `Ошибка сервера (${res.status})`, res.status)
  }
  return data as T
}

export const api = {
  me: () => request<Me>('GET', '/me'),
  updateSettings: (patch: Partial<{ daily_new_limit: number; notify_enabled: boolean; timezone: string }>) =>
    request<Me>('PATCH', '/me/settings', patch),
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
}
