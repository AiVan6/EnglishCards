<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { authApi } from '../api/client'
import { setTokens } from '../auth/session'
import { goAfterAuth } from '../auth/finish'
import { haptic } from '../haptic'
import AuthLayout from '../components/AuthLayout.vue'
import PasswordInput from '../components/PasswordInput.vue'
import TelegramLoginButton from '../components/TelegramLoginButton.vue'
import { useTelegramBot } from '../composables/useAuthConfig'

const router = useRouter()
const route = useRoute()
const telegramBot = useTelegramBot()

const login = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

const canSubmit = computed(() => !busy.value && login.value.trim() !== '' && password.value !== '')

async function submit() {
  if (!canSubmit.value) return
  busy.value = true
  error.value = ''
  try {
    setTokens(await authApi.login(login.value, password.value))
    haptic.success()
    await goAfterAuth(router, route)
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Что-то пошло не так'
    haptic.error()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AuthLayout title="Вход">
    <form @submit.prevent="submit">
      <label class="field">
        <span class="field-label">Логин или email</span>
        <input
          v-model="login"
          class="input"
          type="text"
          autocomplete="username"
          autocapitalize="none"
          autocorrect="off"
          spellcheck="false"
          maxlength="254"
          placeholder="anna или anna@example.com"
        />
      </label>
      <label class="field">
        <span class="field-label">Пароль</span>
        <PasswordInput v-model="password" autocomplete="current-password" />
      </label>
      <p v-if="error" class="form-error" role="alert">{{ error }}</p>
      <button type="submit" class="btn btn-primary btn-block" :disabled="!canSubmit">
        {{ busy ? 'Входим…' : 'Войти' }}
      </button>
    </form>
    <TelegramLoginButton v-if="telegramBot" :bot="telegramBot" auth-path="/auth/telegram" />
    <template #footer>
      Нет аккаунта? <RouterLink :to="{ path: '/register', query: route.query }">Зарегистрироваться</RouterLink>
    </template>
  </AuthLayout>
</template>
