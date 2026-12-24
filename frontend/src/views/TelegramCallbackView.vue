<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { authApi } from '../api/client'
import { setTokens } from '../auth/session'
import { haptic } from '../haptic'

// The Telegram Login Widget redirects here with the signed user fields in the query.
// The first sign-in with a Telegram account creates a new app account for it.
const route = useRoute()
const router = useRouter()
const error = ref('')

const FIELDS = ['id', 'first_name', 'last_name', 'username', 'photo_url', 'auth_date', 'hash']

onMounted(async () => {
  const data: Record<string, string> = {}
  for (const key of FIELDS) {
    const v = route.query[key]
    if (typeof v === 'string') data[key] = v
  }
  // Drop the signed data from the address bar and history right away.
  window.history.replaceState(window.history.state, '', route.path)

  try {
    if (!data.hash) throw new Error('Вход через Telegram был отменён')
    setTokens(await authApi.telegram(data))
    haptic.success()
    router.replace('/cards')
  } catch (err) {
    haptic.error()
    error.value = err instanceof Error ? err.message : 'Что-то пошло не так'
  }
})
</script>

<template>
  <main class="callback">
    <template v-if="!error">
      <div class="spinner" aria-hidden="true" />
      <p>Входим через Telegram…</p>
    </template>
    <template v-else>
      <p class="error" role="alert">{{ error }}</p>
      <RouterLink to="/login" class="btn btn-primary">Вернуться ко входу</RouterLink>
    </template>
  </main>
</template>

<style scoped>
.callback {
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 16px;
  padding: 24px;
  text-align: center;
  color: var(--hint);
}
.error {
  color: var(--danger);
  max-width: 320px;
}
.btn {
  text-decoration: none;
}
.spinner {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  border: 3px solid var(--accent-soft);
  border-top-color: var(--accent);
  animation: spin 0.8s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
