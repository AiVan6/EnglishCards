// Thin wrapper over the Telegram WebApp SDK (loaded from telegram.org in index.html).
// Works outside Telegram too (plain browser for development): every call is optional.

interface TelegramBackButton {
  show(): void
  hide(): void
  onClick(cb: () => void): void
  offClick(cb: () => void): void
}

interface TelegramWebApp {
  initData: string
  initDataUnsafe: { user?: { first_name?: string } }
  colorScheme: 'light' | 'dark'
  ready(): void
  expand(): void
  disableVerticalSwipes?(): void
  setHeaderColor?(color: string): void
  setBackgroundColor?(color: string): void
  onEvent(event: string, cb: () => void): void
  BackButton: TelegramBackButton
  HapticFeedback?: {
    impactOccurred(style: 'light' | 'medium' | 'heavy' | 'rigid' | 'soft'): void
    notificationOccurred(type: 'error' | 'success' | 'warning'): void
    selectionChanged(): void
  }
  isVersionAtLeast?(version: string): boolean
}

declare global {
  interface Window {
    Telegram?: { WebApp?: TelegramWebApp }
  }
}

// The SDK script defines window.Telegram.WebApp even in a regular browser,
// so we treat the app as "inside Telegram" only when initData is present.
const sdk = window.Telegram?.WebApp
export const tg: TelegramWebApp | undefined = sdk?.initData ? sdk : undefined

/** Raw initData string that the backend validates. Empty outside Telegram. */
export const initData = tg?.initData ?? ''

export function initTelegram() {
  if (!tg) return
  tg.ready()
  tg.expand()
  if (tg.isVersionAtLeast?.('7.7')) tg.disableVerticalSwipes?.()
  syncColorScheme()
  tg.onEvent('themeChanged', syncColorScheme)
}

function syncColorScheme() {
  if (!tg) return
  document.documentElement.dataset.theme = tg.colorScheme
  // Match Telegram's header/background with the app background.
  if (tg.isVersionAtLeast?.('6.1')) {
    tg.setHeaderColor?.('secondary_bg_color')
    tg.setBackgroundColor?.('secondary_bg_color')
  }
}

export const haptic = {
  tap: () => tg?.HapticFeedback?.impactOccurred('light'),
  success: () => tg?.HapticFeedback?.notificationOccurred('success'),
  warning: () => tg?.HapticFeedback?.notificationOccurred('warning'),
  error: () => tg?.HapticFeedback?.notificationOccurred('error'),
  select: () => tg?.HapticFeedback?.selectionChanged(),
}

/** Shows Telegram's native back button while `cb` is registered. Returns a cleanup function. */
export function useBackButton(cb: () => void): () => void {
  if (!tg?.isVersionAtLeast?.('6.1')) return () => {}
  tg.BackButton.onClick(cb)
  tg.BackButton.show()
  return () => {
    tg.BackButton.offClick(cb)
    tg.BackButton.hide()
  }
}
