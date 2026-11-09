import { ref } from 'vue'
import { speech } from '../speech'
import { useToast } from './useToast'

const speakingText = ref<string | null>(null)

export function useSpeech() {
  const toast = useToast()

  async function speak(text: string) {
    if (!speech.isAvailable()) {
      toast.show('Озвучка недоступна на этом устройстве', 'error')
      return
    }
    speakingText.value = text
    try {
      await speech.speak(text)
    } catch (err) {
      toast.error(err)
    } finally {
      if (speakingText.value === text) speakingText.value = null
    }
  }

  return { available: speech.isAvailable(), speakingText, speak }
}
