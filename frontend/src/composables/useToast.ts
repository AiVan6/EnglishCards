import { ref } from 'vue'
import { ApiError } from '../api/client'
import { haptic } from '../telegram'

const message = ref('')
const kind = ref<'info' | 'error'>('info')
let timer: ReturnType<typeof setTimeout> | undefined

function show(text: string, type: 'info' | 'error' = 'info') {
  message.value = text
  kind.value = type
  if (type === 'error') haptic.error()
  clearTimeout(timer)
  timer = setTimeout(() => (message.value = ''), 3200)
}

export function useToast() {
  return {
    message,
    kind,
    show,
    error: (err: unknown) => show(err instanceof ApiError || err instanceof Error ? err.message : 'Что-то пошло не так', 'error'),
  }
}
