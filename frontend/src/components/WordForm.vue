<script setup lang="ts">
import { nextTick, onMounted, reactive, ref } from 'vue'
import type { Word } from '../api/types'
import { useWords } from '../composables/useWords'
import { useToast } from '../composables/useToast'
import { haptic } from '../telegram'
import ToggleSwitch from './ToggleSwitch.vue'
import SpeakButton from './SpeakButton.vue'

const props = defineProps<{ word: Word | null }>()
const emit = defineEmits<{ done: [] }>()

const { create, update, remove, setIncluded } = useWords()
const toast = useToast()

const form = reactive({
  english: props.word?.english ?? '',
  translation: props.word?.translation ?? '',
  transcription: props.word?.transcription ?? '',
})
const included = ref(props.word?.included ?? true)
const saving = ref(false)
const confirmDelete = ref(false)
const englishInput = ref<HTMLInputElement | null>(null)

onMounted(async () => {
  if (!props.word) {
    await nextTick()
    englishInput.value?.focus()
  }
})

async function submit() {
  if (saving.value) return
  if (!form.english.trim() || !form.translation.trim()) {
    toast.show('Заполните слово и перевод', 'error')
    return
  }
  saving.value = true
  try {
    if (props.word) {
      await update(props.word.id, { ...form })
      toast.show('Сохранено')
    } else {
      await create({ ...form })
      toast.show('Слово добавлено')
    }
    haptic.success()
    emit('done')
  } catch (err) {
    toast.error(err)
  } finally {
    saving.value = false
  }
}

async function toggleIncluded(value: boolean) {
  if (!props.word) return
  included.value = value
  try {
    await setIncluded([props.word.id], value)
  } catch (err) {
    included.value = !value
    toast.error(err)
  }
}

async function onDelete() {
  if (!props.word || saving.value) return
  if (!confirmDelete.value) {
    confirmDelete.value = true
    haptic.warning()
    return
  }
  saving.value = true
  try {
    await remove(props.word.id)
    toast.show('Слово удалено')
    emit('done')
  } catch (err) {
    toast.error(err)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <form @submit.prevent="submit">
    <label class="field">
      <span class="field-label">Английское слово</span>
      <div class="with-action">
        <input
          ref="englishInput"
          v-model="form.english"
          class="input english"
          lang="en"
          autocapitalize="off"
          autocomplete="off"
          spellcheck="false"
          maxlength="100"
          enterkeyhint="next"
          placeholder="apple"
        />
        <SpeakButton v-if="form.english.trim()" :text="form.english.trim()" />
      </div>
    </label>
    <label class="field">
      <span class="field-label">Перевод</span>
      <input v-model="form.translation" class="input" maxlength="200" enterkeyhint="next" placeholder="яблоко" />
    </label>
    <label class="field">
      <span class="field-label">Транскрипция (необязательно)</span>
      <input
        v-model="form.transcription"
        class="input"
        autocapitalize="off"
        autocomplete="off"
        spellcheck="false"
        maxlength="100"
        enterkeyhint="done"
        placeholder="[ˈæp.əl]"
      />
    </label>

    <div v-if="word" class="include-row">
      <div>
        <div>Участвует в обучении</div>
        <div class="hint">Исключённые слова не показываются на карточках</div>
      </div>
      <ToggleSwitch :model-value="included" label="Участвует в обучении" @update:model-value="toggleIncluded" />
    </div>

    <button type="submit" class="btn btn-primary btn-block" :disabled="saving">
      {{ word ? 'Сохранить' : 'Добавить слово' }}
    </button>
    <button v-if="word" type="button" class="btn btn-danger btn-block delete" :disabled="saving" @click="onDelete">
      {{ confirmDelete ? 'Нажмите ещё раз, чтобы удалить' : 'Удалить слово' }}
    </button>
  </form>
</template>

<style scoped>
.with-action {
  display: flex;
  gap: 10px;
  align-items: center;
}
.english {
  font-size: 20px;
  font-weight: 600;
}
.include-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 4px 20px;
}
.hint {
  font-size: 13px;
  color: var(--hint);
}
.delete {
  margin-top: 10px;
}
</style>
