<script setup lang="ts">
import { onMounted, ref } from 'vue'

// Official Telegram Login Widget in redirect mode: after confirming in Telegram the browser
// returns to `authPath` with the signed user fields in the query string.
// Redirect (not popup) works reliably on phones and in apps installed to the Home Screen.
// The bot's domain must be set in @BotFather (/setdomain), otherwise the widget shows "Bot domain invalid".
const props = defineProps<{ bot: string; authPath: string }>()

const container = ref<HTMLDivElement>()
const failed = ref(false)

onMounted(() => {
  const script = document.createElement('script')
  script.async = true
  script.src = 'https://telegram.org/js/telegram-widget.js?22'
  script.dataset.telegramLogin = props.bot
  script.dataset.size = 'large'
  script.dataset.radius = '14'
  script.dataset.userpic = 'false'
  script.dataset.lang = 'ru'
  script.dataset.authUrl = new URL(props.authPath, window.location.origin).href
  script.onerror = () => (failed.value = true)
  container.value?.appendChild(script)
})
</script>

<template>
  <div class="tg">
    <div class="divider"><span>или</span></div>
    <div ref="container" class="tg-login">
      <p v-if="failed" class="note">Не удалось загрузить кнопку Telegram. Проверьте интернет.</p>
    </div>
  </div>
</template>

<style scoped>
.divider {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 18px 0 14px;
  color: var(--hint);
  font-size: 13px;
}
.divider::before,
.divider::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--separator);
}
.tg-login {
  display: flex;
  justify-content: center;
  min-height: 40px;
}
.note {
  font-size: 13px;
  color: var(--hint);
  margin: 0;
}
</style>
