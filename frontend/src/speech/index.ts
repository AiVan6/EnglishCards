// Pronunciation is hidden behind a small interface so Web Speech API can later be
// replaced with an external TTS service (e.g. a provider that plays an audio URL)
// without touching components.

export interface SpeechProvider {
  /** Whether pronunciation can work on this device. */
  isAvailable(): boolean
  speak(text: string): Promise<void>
}

export class WebSpeechProvider implements SpeechProvider {
  private voice: SpeechSynthesisVoice | null = null

  constructor() {
    if (!this.isAvailable()) return
    this.pickVoice()
    // Voices are often loaded asynchronously.
    speechSynthesis.addEventListener?.('voiceschanged', () => this.pickVoice())
  }

  isAvailable(): boolean {
    return typeof window !== 'undefined' && 'speechSynthesis' in window && 'SpeechSynthesisUtterance' in window
  }

  private pickVoice() {
    const voices = speechSynthesis.getVoices()
    const byLang = (lang: string) => voices.filter((v) => v.lang.replace('_', '-').toLowerCase() === lang)
    const candidates = [...byLang('en-us'), ...byLang('en-gb')]
    // Prefer higher quality local voices, then any en-US/en-GB, then any English voice.
    this.voice =
      candidates.find((v) => v.localService) ??
      candidates[0] ??
      voices.find((v) => v.lang.toLowerCase().startsWith('en')) ??
      null
  }

  speak(text: string): Promise<void> {
    if (!this.isAvailable()) return Promise.reject(new Error('Озвучка недоступна на этом устройстве'))
    return new Promise((resolve, reject) => {
      speechSynthesis.cancel()
      const u = new SpeechSynthesisUtterance(text)
      u.lang = this.voice?.lang ?? 'en-US'
      if (this.voice) u.voice = this.voice
      u.rate = 0.9
      u.onend = () => resolve()
      u.onerror = (e) => {
        // "interrupted"/"canceled" happen when the user taps again — not an error for us.
        if (e.error === 'interrupted' || e.error === 'canceled') resolve()
        else if (!this.voice && speechSynthesis.getVoices().length === 0)
          reject(new Error('На этом устройстве не установлен голос для озвучки'))
        else reject(new Error('Не удалось воспроизвести произношение'))
      }
      speechSynthesis.speak(u)
    })
  }
}

export const speech: SpeechProvider = new WebSpeechProvider()
