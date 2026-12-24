export type WordStatus = 'new' | 'learning' | 'learned'

export interface Word {
  id: number
  english: string
  translation: string
  transcription: string
  included: boolean
  status: WordStatus
  due_at: string | null
  created_at: string
}

export interface WordInput {
  english: string
  translation: string
  transcription: string
}

export type StudyMode = 'ru_en' | 'en_ru'

export interface Card {
  id: number
  english: string
  translation: string
  transcription: string
  is_new: boolean
}

export interface NextCard {
  card: Card | null
  summary: {
    due_now: number
    new_left: number
    new_total: number
    included: number
    next_due_at: string | null
  }
}

export interface NotificationSlot {
  slot: number
  time: string
  enabled: boolean
}

export interface Me {
  user: { id: number; name: string; login: string; email: string; telegram: boolean; telegram_username: string }
  settings: {
    daily_new_limit: number
    notify_enabled: boolean
    timezone: string
    push_devices: number
  }
  notifications: NotificationSlot[]
  stats: {
    total: number
    learned: number
    to_learn: number
    excluded: number
    due_now: number
    new_left: number
  }
}
