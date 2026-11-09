<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api } from '../api/client'
import type { NextCard, StudyMode } from '../api/types'
import { useToast } from '../composables/useToast'
import { haptic } from '../telegram'
import StudyCard from '../components/StudyCard.vue'

const MODE_KEY = 'study-mode'
const toast = useToast()

function readMode(): StudyMode {
  try {
    return localStorage.getItem(MODE_KEY) === 'en_ru' ? 'en_ru' : 'ru_en'
  } catch {
    return 'ru_en'
  }
}

const mode = ref<StudyMode>(readMode())
const state = ref<NextCard | null>(null)
const loading = ref(true)
const submitting = ref(false)
const revealed = ref(false)
const lastKnown = ref(true)
// Every shown card gets a new key, so the same word coming back is still animated.
const cardKey = ref(0)
// answer_id is kept for the current card until the server confirms it:
// a retry after a network error re-sends the same id and can't be applied twice.
let pendingAnswer: { wordId: number; known: boolean; id: string } | null = null

const card = computed(() => state.value?.card ?? null)
const summary = computed(() => state.value?.summary)

const labels = computed(() =>
  mode.value === 'ru_en' ? { no: 'Не знаю', yes: 'Знаю' } : { no: 'Не запомнил', yes: 'Запомнил' },
)

watch(mode, (m) => {
  revealed.value = false
  haptic.select()
  try {
    localStorage.setItem(MODE_KEY, m)
  } catch {
    /* storage unavailable — mode just won't be remembered */
  }
})

function setState(next: NextCard) {
  state.value = next
  revealed.value = false
  cardKey.value++
  scheduleRefresh()
}

async function load() {
  try {
    setState(await api.nextCard())
  } catch (err) {
    toast.error(err)
  } finally {
    loading.value = false
  }
}

function uuid(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const b = crypto.getRandomValues(new Uint8Array(16))
  b[6] = (b[6] & 0x0f) | 0x40
  b[8] = (b[8] & 0x3f) | 0x80
  const h = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`
}

async function answer(known: boolean) {
  const current = card.value
  if (!current || submitting.value) return
  submitting.value = true
  if (!pendingAnswer || pendingAnswer.wordId !== current.id || pendingAnswer.known !== known) {
    pendingAnswer = { wordId: current.id, known, id: uuid() }
  }
  known ? haptic.success() : haptic.tap()
  try {
    const next = await api.answer({ word_id: current.id, mode: mode.value, known, answer_id: pendingAnswer.id })
    pendingAnswer = null
    lastKnown.value = known
    setState(next)
  } catch (err) {
    toast.error(err)
    // The word may have been deleted meanwhile — move on.
    if ((err as { status?: number }).status === 404) {
      pendingAnswer = null
      await load()
    }
  } finally {
    submitting.value = false
  }
}

// When the queue is empty, refresh automatically once the next word becomes due.
let refreshTimer: ReturnType<typeof setTimeout> | undefined
const now = ref(Date.now())
const clock = setInterval(() => (now.value = Date.now()), 30_000)

function scheduleRefresh() {
  clearTimeout(refreshTimer)
  const due = summary.value?.next_due_at
  if (card.value || !due) return
  const ms = Math.min(Math.max(new Date(due).getTime() - Date.now(), 0) + 500, 60 * 60 * 1000)
  refreshTimer = setTimeout(load, ms)
}

const nextIn = computed(() => {
  const due = summary.value?.next_due_at
  if (!due) return ''
  const mins = Math.max(1, Math.ceil((new Date(due).getTime() - now.value) / 60_000))
  const h = Math.floor(mins / 60)
  const m = mins % 60
  return h ? `${h} ч ${m} мин` : `${m} мин`
})

// Reopening the app (returning from background) reloads the actual queue.
function onVisible() {
  if (document.visibilityState === 'visible' && !submitting.value) load()
}

onMounted(() => {
  load()
  document.addEventListener('visibilitychange', onVisible)
})
onBeforeUnmount(() => {
  clearTimeout(refreshTimer)
  clearInterval(clock)
  document.removeEventListener('visibilitychange', onVisible)
})
</script>

<template>
  <main class="page cards-page">
    <div class="modes" role="tablist">
      <button type="button" role="tab" :aria-selected="mode === 'ru_en'" :class="{ active: mode === 'ru_en' }" @click="mode = 'ru_en'">
        Русский → English
      </button>
      <button type="button" role="tab" :aria-selected="mode === 'en_ru'" :class="{ active: mode === 'en_ru' }" @click="mode = 'en_ru'">
        English → Русский
      </button>
    </div>

    <div v-if="summary && card" class="counters">
      <span>К повторению: <b>{{ summary.due_now }}</b></span>
      <span>Новых на сегодня: <b>{{ summary.new_left }}</b></span>
    </div>

    <div v-if="loading" class="empty">Загрузка…</div>

    <template v-else-if="card">
      <div class="stage">
        <Transition :name="lastKnown ? 'card-known' : 'card-unknown'" mode="out-in">
          <StudyCard :key="cardKey" :card="card" :mode="mode" :revealed="revealed" @reveal="revealed = true" />
        </Transition>
      </div>

      <div class="actions">
        <button type="button" class="btn answer no" :disabled="submitting" @click="answer(false)">{{ labels.no }}</button>
        <button type="button" class="btn answer yes" :disabled="submitting" @click="answer(true)">{{ labels.yes }}</button>
      </div>
    </template>

    <div v-else-if="summary && summary.included === 0" class="empty">
      <div class="empty-icon">🗂</div>
      <div class="empty-title">Нет слов для обучения</div>
      <div>Добавьте слова в словарь или включите их в обучение в личном кабинете</div>
      <RouterLink to="/dictionary" class="btn btn-primary go">Открыть словарь</RouterLink>
    </div>

    <div v-else-if="summary" class="empty">
      <div class="empty-icon">🎉</div>
      <div class="empty-title">Всё повторено!</div>
      <div v-if="nextIn">Следующее повторение через {{ nextIn }}</div>
      <div v-if="summary.new_total > 0 && summary.new_left === 0" class="limit-note">
        Новые слова на сегодня закончились. Лимит можно изменить в личном кабинете.
      </div>
    </div>
  </main>
</template>

<style scoped>
.cards-page {
  display: flex;
  flex-direction: column;
}
.modes {
  display: flex;
  padding: 3px;
  border-radius: 14px;
  background: var(--surface);
  margin-top: 4px;
}
.modes button {
  flex: 1;
  min-height: 42px;
  border-radius: 11px;
  font-size: 14px;
  font-weight: 600;
  color: var(--hint);
  transition:
    background 0.2s ease,
    color 0.2s ease;
}
.modes button.active {
  background: var(--accent);
  color: var(--accent-text);
}
.counters {
  display: flex;
  justify-content: center;
  gap: 16px;
  margin: 14px 0 4px;
  font-size: 13px;
  color: var(--hint);
}
.counters b {
  color: var(--text);
  font-weight: 600;
}
.stage {
  margin-top: 12px;
}
.actions {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  margin-top: 20px;
}
.answer {
  min-height: 60px;
  font-size: 17px;
}
.answer.no {
  background: var(--danger-soft);
  color: var(--danger);
}
.answer.yes {
  background: var(--success);
  color: #fff;
}
.go {
  margin-top: 20px;
  text-decoration: none;
}
.limit-note {
  margin-top: 12px;
  font-size: 14px;
}

/* Card change: "known" cards fly left, "unknown" ones drop down (they'll be back soon). */
.card-known-enter-active,
.card-known-leave-active,
.card-unknown-enter-active,
.card-unknown-leave-active {
  transition:
    transform 0.22s cubic-bezier(0.2, 0.8, 0.2, 1),
    opacity 0.22s ease;
}
.card-known-leave-to {
  transform: translateX(-40%) rotate(-4deg);
  opacity: 0;
}
.card-unknown-leave-to {
  transform: translateY(24px) scale(0.96);
  opacity: 0;
}
.card-known-enter-from,
.card-unknown-enter-from {
  transform: scale(0.94);
  opacity: 0;
}
</style>
