<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { Word } from '../api/types'
import { useWords } from '../composables/useWords'
import { useToast } from '../composables/useToast'
import WordItem from '../components/WordItem.vue'
import WordForm from '../components/WordForm.vue'
import BottomSheet from '../components/BottomSheet.vue'

const { words, loaded, load } = useWords()
const toast = useToast()

const query = ref('')
const sheetOpen = ref(false)
const editing = ref<Word | null>(null)
// Remount the form on every open so it starts from fresh values.
const formKey = ref(0)

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return words.value
  return words.value.filter((w) => w.english.toLowerCase().includes(q) || w.translation.toLowerCase().includes(q))
})

function openAdd() {
  editing.value = null
  formKey.value++
  sheetOpen.value = true
}

function openEdit(word: Word) {
  editing.value = word
  formKey.value++
  sheetOpen.value = true
}

onMounted(() => load().catch(toast.error))
</script>

<template>
  <main class="page">
    <h1 class="page-title">
      Словарь <span v-if="words.length" class="count">{{ words.length }}</span>
    </h1>

    <input v-if="words.length > 5" v-model="query" class="input search" type="search" placeholder="Поиск по словам" />

    <div v-if="!loaded" class="empty">Загрузка…</div>

    <div v-else-if="!words.length" class="empty">
      <div class="empty-icon">📖</div>
      <div class="empty-title">Словарь пока пуст</div>
      <div>Добавьте первые слова, чтобы начать учить их на карточках</div>
    </div>

    <div v-else-if="!filtered.length" class="empty">Ничего не найдено</div>

    <TransitionGroup v-else tag="div" name="list" class="section">
      <WordItem v-for="word in filtered" :key="word.id" :word="word" @edit="openEdit(word)" />
    </TransitionGroup>

    <button type="button" class="btn btn-primary fab" @click="openAdd">
      <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true">
        <path d="M12 5v14M5 12h14" />
      </svg>
      Добавить слово
    </button>

    <BottomSheet :open="sheetOpen" :title="editing ? 'Редактировать слово' : 'Новое слово'" @close="sheetOpen = false">
      <WordForm :key="formKey" :word="editing" @done="sheetOpen = false" />
    </BottomSheet>
  </main>
</template>

<style scoped>
.count {
  font-size: 18px;
  font-weight: 500;
  color: var(--hint);
  margin-left: 4px;
}
.search {
  margin-bottom: 14px;
  background: var(--surface);
}
.fab {
  position: fixed;
  z-index: 10;
  left: 50%;
  transform: translateX(-50%);
  bottom: calc(var(--tabbar-h) + var(--safe-bottom) + 14px);
  box-shadow: 0 8px 24px color-mix(in srgb, var(--accent) 40%, transparent);
  white-space: nowrap;
}
.fab:active:not(:disabled) {
  transform: translateX(-50%) scale(0.97);
}
.page {
  /* room for the floating button */
  padding-bottom: calc(var(--tabbar-h) + var(--safe-bottom) + 90px);
}
.list-enter-active,
.list-leave-active {
  transition:
    opacity 0.25s ease,
    transform 0.25s ease;
}
.list-enter-from,
.list-leave-to {
  opacity: 0;
  transform: translateX(-12px);
}
</style>
