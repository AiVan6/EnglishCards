<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useWords } from '../composables/useWords'
import { useToast } from '../composables/useToast'
import { haptic, tg, useBackButton } from '../telegram'

const router = useRouter()
const { words, loaded, load, setIncluded } = useWords()
const toast = useToast()
const query = ref('')

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return words.value
  return words.value.filter((w) => w.english.toLowerCase().includes(q) || w.translation.toLowerCase().includes(q))
})
const includedCount = computed(() => words.value.filter((w) => w.included).length)

function toggle(id: number, included: boolean) {
  haptic.select()
  setIncluded([id], included).catch(toast.error)
}

function setAll(included: boolean) {
  haptic.tap()
  // With a search active, the action applies only to the visible words.
  const ids = query.value.trim() ? filtered.value.map((w) => w.id) : 'all'
  if (ids !== 'all' && ids.length === 0) return
  setIncluded(ids, included).catch(toast.error)
}

const releaseBack = useBackButton(() => router.push('/profile'))
onBeforeUnmount(releaseBack)
onMounted(() => load().catch(toast.error))
</script>

<template>
  <main class="page">
    <button v-if="!tg" type="button" class="back" @click="router.push('/profile')">‹ Назад</button>
    <h1 class="page-title">Слова для обучения</h1>
    <p class="lead">
      Отмеченные слова участвуют в карточках. Снимите отметку, чтобы временно исключить слово — прогресс по нему сохранится.
    </p>

    <div v-if="!loaded" class="empty">Загрузка…</div>
    <div v-else-if="!words.length" class="empty">
      <div class="empty-title">Словарь пуст</div>
      <RouterLink to="/dictionary" class="btn btn-primary go">Добавить слова</RouterLink>
    </div>

    <template v-else>
      <input v-if="words.length > 5" v-model="query" class="input search" type="search" placeholder="Поиск" />
      <div class="toolbar">
        <span class="hint">Выбрано {{ includedCount }} из {{ words.length }}</span>
        <div class="toolbar-actions">
          <button type="button" class="link" @click="setAll(true)">Выбрать все</button>
          <button type="button" class="link" @click="setAll(false)">Снять все</button>
        </div>
      </div>

      <div class="section">
        <label v-for="w in filtered" :key="w.id" class="item">
          <input type="checkbox" class="check" :checked="w.included" @change="toggle(w.id, ($event.target as HTMLInputElement).checked)" />
          <span class="text">
            <span class="english" lang="en">{{ w.english }}</span>
            <span class="translation">{{ w.translation }}</span>
          </span>
          <span v-if="w.status === 'learned'" class="badge">выучено</span>
        </label>
        <div v-if="!filtered.length" class="empty">Ничего не найдено</div>
      </div>
    </template>
  </main>
</template>

<style scoped>
.back {
  color: var(--link);
  font-size: 17px;
  min-height: 44px;
}
.lead {
  color: var(--hint);
  font-size: 14px;
  margin: -6px 4px 16px;
}
.search {
  background: var(--surface);
  margin-bottom: 10px;
}
.toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  margin: 0 4px 10px;
  flex-wrap: wrap;
}
.toolbar-actions {
  display: flex;
  gap: 16px;
}
.hint {
  color: var(--hint);
  font-size: 14px;
}
.link {
  color: var(--link);
  font-size: 15px;
  font-weight: 500;
  min-height: 36px;
}
.item {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 12px 16px;
  min-height: 60px;
  cursor: pointer;
}
.item + .item {
  border-top: 0.5px solid var(--separator);
}
.check {
  width: 24px;
  height: 24px;
  flex-shrink: 0;
  accent-color: var(--accent);
}
.text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.english {
  font-size: 18px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.translation {
  color: var(--hint);
  font-size: 15px;
}
.badge {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 8px;
  background: var(--success-soft);
  color: var(--success);
}
.go {
  margin-top: 16px;
  text-decoration: none;
}
</style>
