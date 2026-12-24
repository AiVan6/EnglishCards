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

const name = ref('')
const login = ref('')
const email = ref('')
const password = ref('')
const password2 = ref('')
const error = ref('')
const busy = ref(false)

// Quick checks while typing; the server validates everything again.
const loginOk = computed(() => /^[A-Za-z][A-Za-z0-9_.-]{2,31}$/.test(login.value.trim()))
const emailOk = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value.trim()))
const passwordOk = computed(() => password.value.length >= 8)
const mismatch = computed(() => password2.value !== '' && password2.value !== password.value)

const canSubmit = computed(
  () => !busy.value && loginOk.value && emailOk.value && passwordOk.value && password2.value === password.value,
)

async function submit() {
  if (!canSubmit.value) return
  busy.value = true
  error.value = ''
  try {
    setTokens(
      await authApi.register({ name: name.value, login: login.value, email: email.value, password: password.value }),
    )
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
  <AuthLayout title="Регистрация" lead="Создайте аккаунт — словарь и прогресс будут доступны с любого устройства.">
    <form novalidate @submit.prevent="submit">
      <label class="field">
        <span class="field-label">Имя <span class="optional">(необязательно)</span></span>
        <input v-model="name" class="input" type="text" autocomplete="given-name" maxlength="60" placeholder="Анна" />
      </label>
      <label class="field">
        <span class="field-label">Логин</span>
        <input
          v-model="login"
          class="input"
          type="text"
          autocomplete="username"
          autocapitalize="none"
          autocorrect="off"
          spellcheck="false"
          maxlength="32"
          placeholder="anna"
        />
        <span class="field-hint" :class="{ bad: login && !loginOk }">
          Латинские буквы, цифры, «_», «.», «-»; от 3 символов, начинается с буквы
        </span>
      </label>
      <label class="field">
        <span class="field-label">Email</span>
        <input
          v-model="email"
          class="input"
          type="email"
          inputmode="email"
          autocomplete="email"
          autocapitalize="none"
          maxlength="254"
          placeholder="anna@example.com"
        />
      </label>
      <label class="field">
        <span class="field-label">Пароль</span>
        <PasswordInput v-model="password" autocomplete="new-password" placeholder="Не меньше 8 символов" />
      </label>
      <label class="field">
        <span class="field-label">Пароль ещё раз</span>
        <PasswordInput v-model="password2" autocomplete="new-password" />
        <span v-if="mismatch" class="field-hint bad">Пароли не совпадают</span>
      </label>
      <p v-if="error" class="form-error" role="alert">{{ error }}</p>
      <button type="submit" class="btn btn-primary btn-block" :disabled="!canSubmit">
        {{ busy ? 'Создаём аккаунт…' : 'Зарегистрироваться' }}
      </button>
    </form>
    <TelegramLoginButton v-if="telegramBot" :bot="telegramBot" auth-path="/auth/telegram" />
    <template #footer>
      Уже есть аккаунт? <RouterLink :to="{ path: '/login', query: route.query }">Войти</RouterLink>
    </template>
  </AuthLayout>
</template>

<style scoped>
.optional {
  color: var(--hint);
  font-weight: 400;
}
.field-hint.bad {
  color: var(--danger);
}
</style>
