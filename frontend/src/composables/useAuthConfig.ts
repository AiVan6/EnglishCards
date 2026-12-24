import { onMounted, ref } from 'vue'

let cached: Promise<{ telegram_bot: string }> | null = null

/** Public auth settings: the Telegram bot for the Login Widget ("" — Telegram sign-in is off). */
export function useTelegramBot() {
  const bot = ref('')
  onMounted(async () => {
    cached ??= fetch('/api/auth/config')
      .then((r) => (r.ok ? r.json() : { telegram_bot: '' }))
      .catch(() => {
        cached = null
        return { telegram_bot: '' }
      })
    bot.value = (await cached).telegram_bot
  })
  return bot
}
