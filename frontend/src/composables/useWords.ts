import { ref } from 'vue'
import { api } from '../api/client'
import type { Word, WordInput } from '../api/types'

// Shared between the dictionary and the word-selection screen.
const words = ref<Word[]>([])
const loaded = ref(false)
const loading = ref(false)

async function load() {
  loading.value = true
  try {
    words.value = await api.words()
    loaded.value = true
  } finally {
    loading.value = false
  }
}

async function create(input: WordInput) {
  const word = await api.createWord(input)
  words.value = [word, ...words.value]
  return word
}

async function update(id: number, input: WordInput) {
  const word = await api.updateWord(id, input)
  words.value = words.value.map((w) => (w.id === id ? word : w))
  return word
}

async function remove(id: number) {
  await api.deleteWord(id)
  words.value = words.value.filter((w) => w.id !== id)
}

/** Optimistically updates the "included" flag and rolls back on error. */
async function setIncluded(ids: number[] | 'all', included: boolean) {
  const prev = words.value
  const set = ids === 'all' ? null : new Set(ids)
  words.value = words.value.map((w) => (!set || set.has(w.id) ? { ...w, included } : w))
  try {
    await api.setIncluded(ids === 'all' ? { all: true, included } : { ids, included })
  } catch (err) {
    words.value = prev
    throw err
  }
}

export function useWords() {
  return { words, loaded, loading, load, create, update, remove, setIncluded }
}
