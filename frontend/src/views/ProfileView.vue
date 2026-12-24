<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, authApi } from '../api/client'
import type { Me, NotificationSlot } from '../api/types'
import { clearTokens } from '../auth/session'
import { useMe } from '../composables/useMe'
import { useToast } from '../composables/useToast'
import { haptic } from '../haptic'
import { disablePush, enablePush, isStandalone, pushState, type PushState } from '../push'
import ToggleSwitch from '../components/ToggleSwitch.vue'
import BottomSheet from '../components/BottomSheet.vue'

const { me, load } = useMe()
const toast = useToast()

const SLOT_LABELS: Record<number, string> = {
  1: 'Утро',
  2: 'Обед',
  3: 'Середина дня',
  4: 'Вечер',
  5: 'Перед сном',
}

const timezones = computed(() => {
  const list = Intl.supportedValuesOf?.('timeZone') ?? []
  const current = me.value?.settings.timezone
  return current && !list.includes(current) ? [current, ...list] : list
})

const displayName = computed(() => me.value?.user.name || 'Без имени')
const initial = computed(() => (me.value?.user.name || '?').slice(0, 1).toUpperCase())

// Changes are shown immediately; on error the real state is reloaded from the server.
async function save(request: () => Promise<Me>) {
  try {
    me.value = await request()
  } catch (err) {
    toast.error(err)
    load().catch(() => {})
  }
}

// Daily limit: change locally right away, save after a short pause.
let limitTimer: ReturnType<typeof setTimeout> | undefined
function changeLimit(delta: number) {
  if (!me.value) return
  const value = Math.min(100, Math.max(1, me.value.settings.daily_new_limit + delta))
  if (value === me.value.settings.daily_new_limit) return
  me.value.settings.daily_new_limit = value
  haptic.select()
  clearTimeout(limitTimer)
  limitTimer = setTimeout(() => save(() => api.updateSettings({ daily_new_limit: value })), 600)
}
onBeforeUnmount(() => clearTimeout(limitTimer))

function setNotify(enabled: boolean) {
  if (me.value) me.value.settings.notify_enabled = enabled
  save(() => api.updateSettings({ notify_enabled: enabled }))
}

function setTimezone(tz: string) {
  save(() => api.updateSettings({ timezone: tz }))
}

function saveSlots(slots: NotificationSlot[]) {
  if (me.value) me.value.notifications = slots
  save(() => api.updateNotifications(slots))
}

function setSlotEnabled(slot: NotificationSlot, enabled: boolean) {
  saveSlots(me.value!.notifications.map((s) => (s.slot === slot.slot ? { ...s, enabled } : s)))
}

function setSlotTime(slot: NotificationSlot, event: Event) {
  const input = event.target as HTMLInputElement
  const time = input.value
  if (!time || time < '09:00' || time > '21:00') {
    toast.show('Напоминания можно ставить с 09:00 до 21:00', 'error')
    input.value = slot.time
    return
  }
  saveSlots(me.value!.notifications.map((s) => (s.slot === slot.slot ? { ...s, time } : s)))
}

// --- Name
const nameSheet = ref(false)
const nameDraft = ref('')
function editName() {
  nameDraft.value = me.value?.user.name ?? ''
  nameSheet.value = true
}
async function saveName() {
  const name = nameDraft.value.trim()
  if (!name) return
  nameSheet.value = false
  await save(() => api.updateSettings({ name }))
}

// --- Push notifications on this device
const push = ref<PushState | null>(null)
const pushBusy = ref(false)
const isApple = /iPad|iPhone|iPod|Macintosh/.test(navigator.userAgent)

async function togglePush(enabled: boolean) {
  pushBusy.value = true
  try {
    push.value = enabled ? await enablePush() : await disablePush()
    if (enabled && push.value === 'denied') toast.show('Уведомления запрещены в настройках браузера', 'error')
    await load()
  } catch (err) {
    toast.error(err)
    push.value = await pushState().catch(() => 'unsupported' as const)
  } finally {
    pushBusy.value = false
  }
}

async function testPush() {
  try {
    await api.pushTest()
    toast.show('Отправили тестовое уведомление')
  } catch (err) {
    toast.error(err)
  }
}

// --- Logout
const loggingOut = ref(false)
async function logout() {
  if (!confirm('Выйти из аккаунта на этом устройстве?')) return
  loggingOut.value = true
  // Reminders of this account must not keep arriving on this device.
  await disablePush().catch(() => {})
  await authApi.logout().catch(() => {})
  clearTokens()
  window.location.replace('/login')
}

onMounted(() => {
  load().catch(toast.error)
  pushState()
    .then((s) => (push.value = s))
    .catch(() => (push.value = 'unsupported'))
})
</script>

<template>
  <main class="page">
    <div v-if="!me" class="empty">Загрузка…</div>

    <template v-else>
      <header class="profile">
        <div class="avatar">{{ initial }}</div>
        <div class="who">
          <button type="button" class="name" @click="editName">
            {{ displayName }} <span class="edit" aria-label="Изменить имя">✎</span>
          </button>
          <div v-if="me.user.login" class="subtitle">@{{ me.user.login }} · {{ me.user.email }}</div>
          <div v-else-if="me.user.telegram" class="subtitle">
            Telegram{{ me.user.telegram_username ? ' · @' + me.user.telegram_username : '' }}
          </div>
        </div>
      </header>

      <div class="stats">
        <div class="stat">
          <div class="stat-value">{{ me.stats.total }}</div>
          <div class="stat-label">Слов в словаре</div>
        </div>
        <div class="stat">
          <div class="stat-value learned">{{ me.stats.learned }}</div>
          <div class="stat-label">Выучено</div>
        </div>
        <div class="stat">
          <div class="stat-value">{{ me.stats.to_learn }}</div>
          <div class="stat-label">Осталось выучить</div>
        </div>
      </div>

      <h2 class="section-title">Обучение</h2>
      <div class="section">
        <div class="row">
          <div>
            <div>Новых слов в день</div>
            <div class="hint">Повторения не ограничиваются</div>
          </div>
          <div class="stepper">
            <button type="button" aria-label="Меньше" :disabled="me.settings.daily_new_limit <= 1" @click="changeLimit(-1)">−</button>
            <span class="stepper-value">{{ me.settings.daily_new_limit }}</span>
            <button type="button" aria-label="Больше" :disabled="me.settings.daily_new_limit >= 100" @click="changeLimit(1)">+</button>
          </div>
        </div>
        <RouterLink to="/profile/words" class="row link-row">
          <div>Слова для обучения</div>
          <div class="hint">
            {{ me.stats.total - me.stats.excluded }} из {{ me.stats.total }} <span class="chevron">›</span>
          </div>
        </RouterLink>
      </div>

      <h2 class="section-title">Напоминания</h2>
      <div class="section">
        <div class="row">
          <div>
            <div>Уведомления на этом устройстве</div>
            <div v-if="push === 'on'" class="hint">Включены</div>
            <div v-else-if="push === 'denied'" class="hint warn">Запрещены в настройках браузера</div>
            <div v-else-if="push === 'needs-install'" class="hint">Нужно установить приложение</div>
            <div v-else-if="push === 'unsupported'" class="hint">Браузер не поддерживает уведомления</div>
          </div>
          <ToggleSwitch
            v-if="push === 'on' || push === 'off'"
            :model-value="push === 'on'"
            :disabled="pushBusy"
            label="Уведомления на этом устройстве"
            @update:model-value="togglePush"
          />
        </div>
        <button v-if="push === 'on'" type="button" class="row link-row test" @click="testPush">
          Отправить тестовое уведомление
        </button>
        <div class="row">
          <div>Присылать напоминания</div>
          <ToggleSwitch :model-value="me.settings.notify_enabled" label="Присылать напоминания" @update:model-value="setNotify" />
        </div>
        <template v-if="me.settings.notify_enabled">
          <div v-for="slot in me.notifications" :key="slot.slot" class="row">
            <div :class="{ muted: !slot.enabled }">{{ SLOT_LABELS[slot.slot] }}</div>
            <div class="slot-controls">
              <input
                type="time"
                class="time"
                min="09:00"
                max="21:00"
                step="300"
                :value="slot.time"
                :disabled="!slot.enabled"
                @change="setSlotTime(slot, $event)"
              />
              <ToggleSwitch :model-value="slot.enabled" :label="SLOT_LABELS[slot.slot]" @update:model-value="setSlotEnabled(slot, $event)" />
            </div>
          </div>
        </template>
        <label class="row">
          <div>Часовой пояс</div>
          <select class="tz" :value="me.settings.timezone" @change="setTimezone(($event.target as HTMLSelectElement).value)">
            <option v-for="tz in timezones" :key="tz" :value="tz">{{ tz.replaceAll('_', ' ') }}</option>
          </select>
        </label>
      </div>
      <p v-if="push === 'needs-install'" class="section-note">
        На iPhone уведомления работают только у установленного приложения: нажмите «Поделиться»
        <span aria-hidden="true">⎋</span> → «На экран «Домой»», откройте приложение с экрана «Домой» и включите уведомления здесь.
      </p>
      <p v-else-if="push === 'denied'" class="section-note warn">
        Разрешите уведомления для этого сайта в настройках {{ isApple && isStandalone ? 'iPhone (Настройки → Уведомления)' : 'браузера' }}.
      </p>
      <p v-else-if="me.settings.notify_enabled && me.settings.push_devices === 0" class="section-note warn">
        Напоминания включены, но ни на одном устройстве не разрешены уведомления.
      </p>
      <p v-else class="section-note">
        Напоминания приходят с 09:00 до 21:00 по вашему времени и только если есть слова для повторения.
      </p>

      <div class="section logout-section">
        <button type="button" class="row logout" :disabled="loggingOut" @click="logout">Выйти из аккаунта</button>
      </div>

      <BottomSheet :open="nameSheet" title="Ваше имя" @close="nameSheet = false">
        <form class="name-form" @submit.prevent="saveName">
          <input v-model="nameDraft" class="input" type="text" autocomplete="given-name" maxlength="60" placeholder="Имя" />
          <button type="submit" class="btn btn-primary btn-block" :disabled="!nameDraft.trim()">Сохранить</button>
        </form>
      </BottomSheet>
    </template>
  </main>
</template>

<style scoped>
.profile {
  display: flex;
  align-items: center;
  gap: 14px;
  margin: 8px 4px 20px;
}
.avatar {
  width: 60px;
  height: 60px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 26px;
  font-weight: 700;
  background: var(--accent);
  color: var(--accent-text);
}
.who {
  min-width: 0;
}
.name {
  font-size: 22px;
  font-weight: 700;
  text-align: left;
  overflow-wrap: anywhere;
}
.edit {
  font-size: 16px;
  color: var(--hint);
  font-weight: 400;
}
.subtitle {
  overflow-wrap: anywhere;
  color: var(--hint);
}
.test {
  width: 100%;
  color: var(--link);
  justify-content: flex-start;
}
.logout-section {
  margin-top: 24px;
}
.logout {
  width: 100%;
  justify-content: center;
  color: var(--danger);
  font-weight: 500;
}
.logout:active {
  background: var(--bg);
}
.name-form {
  display: grid;
  gap: 14px;
  padding-bottom: 8px;
}
.stats {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 10px;
}
.stat {
  background: var(--surface);
  border-radius: var(--radius);
  padding: 16px 10px;
  text-align: center;
}
.stat-value {
  font-size: 28px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
.stat-value.learned {
  color: var(--success);
}
.stat-label {
  font-size: 12px;
  color: var(--hint);
  margin-top: 2px;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 56px;
  padding: 10px 16px;
}
.row + .row {
  border-top: 0.5px solid var(--separator);
}
.link-row {
  color: inherit;
  text-decoration: none;
}
.link-row:active {
  background: var(--bg);
}
.hint {
  font-size: 13px;
  color: var(--hint);
}
.chevron {
  font-size: 20px;
  margin-left: 4px;
  vertical-align: -2px;
}
.muted {
  color: var(--hint);
}
.stepper {
  display: flex;
  align-items: center;
  gap: 4px;
  background: var(--bg);
  border-radius: 12px;
  padding: 3px;
}
.stepper button {
  width: 40px;
  height: 38px;
  border-radius: 10px;
  font-size: 22px;
  color: var(--link);
}
.stepper button:active:not(:disabled) {
  background: var(--surface);
}
.stepper button:disabled {
  opacity: 0.35;
}
.stepper-value {
  min-width: 32px;
  text-align: center;
  font-weight: 600;
  font-size: 17px;
}
.slot-controls {
  display: flex;
  align-items: center;
  gap: 12px;
}
.time,
.tz {
  border: none;
  background: var(--bg);
  border-radius: 10px;
  padding: 8px 10px;
  font-size: 16px;
  min-height: 38px;
}
.time:disabled {
  opacity: 0.5;
}
.tz {
  max-width: 55%;
}
.warn {
  color: var(--danger);
}
</style>
