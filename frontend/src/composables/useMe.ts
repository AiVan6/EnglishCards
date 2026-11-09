import { ref } from 'vue'
import { api } from '../api/client'
import type { Me } from '../api/types'

const me = ref<Me | null>(null)
const loading = ref(false)

async function load() {
  loading.value = true
  try {
    me.value = await api.me()
  } finally {
    loading.value = false
  }
}

export function useMe() {
  return { me, loading, load }
}
