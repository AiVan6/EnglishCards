<script setup lang="ts">
import type { Card, StudyMode } from '../api/types'
import SpeakButton from './SpeakButton.vue'

defineProps<{ card: Card; mode: StudyMode; revealed: boolean }>()
defineEmits<{ reveal: [] }>()
</script>

<template>
  <div class="card" role="button" tabindex="0" :aria-label="revealed ? 'Карточка' : 'Показать ответ'" @click="$emit('reveal')" @keydown.enter="$emit('reveal')">
    <span v-if="card.is_new" class="badge">Новое слово</span>

    <!-- Русский → Английский -->
    <template v-if="mode === 'ru_en'">
      <div class="main ru">{{ card.translation }}</div>
      <Transition name="reveal" mode="out-in">
        <div v-if="revealed" class="answer">
          <div class="answer-row">
            <span class="answer-en" lang="en">{{ card.english }}</span>
            <SpeakButton :text="card.english" />
          </div>
          <div v-if="card.transcription" class="transcription">{{ card.transcription }}</div>
        </div>
        <div v-else class="hint">Вспомните слово по-английски и произнесите вслух</div>
      </Transition>
    </template>

    <!-- Английский → Русский -->
    <template v-else>
      <div class="main en" lang="en">{{ card.english }}</div>
      <div v-if="card.transcription" class="transcription big">{{ card.transcription }}</div>
      <SpeakButton class="speak" :text="card.english" size="lg" />
      <Transition name="reveal" mode="out-in">
        <div v-if="revealed" class="answer answer-ru">{{ card.translation }}</div>
        <div v-else class="hint">Коснитесь карточки, чтобы увидеть перевод</div>
      </Transition>
    </template>
  </div>
</template>

<style scoped>
.card {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  min-height: min(52dvh, 420px);
  padding: 40px 24px 28px;
  background: var(--surface);
  border-radius: 28px;
  box-shadow: var(--shadow);
  cursor: pointer;
  user-select: none;
}
.badge {
  position: absolute;
  top: 16px;
  left: 50%;
  transform: translateX(-50%);
  font-size: 12px;
  font-weight: 600;
  padding: 4px 10px;
  border-radius: 10px;
  background: var(--accent-soft);
  color: var(--link);
}
.main {
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.15;
  overflow-wrap: anywhere;
}
.main.en {
  font-size: clamp(34px, 11vw, 48px);
}
.main.ru {
  font-size: clamp(30px, 9.5vw, 42px);
}
.transcription {
  color: var(--hint);
  font-size: 17px;
  margin-top: 6px;
}
.transcription.big {
  font-size: 20px;
  margin-top: 10px;
}
.speak {
  margin-top: 20px;
}
.hint {
  margin-top: 28px;
  color: var(--hint);
  font-size: 15px;
  max-width: 260px;
}
.answer {
  margin-top: 26px;
  padding-top: 20px;
  border-top: 1px dashed var(--separator);
  width: 100%;
}
.answer-row {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
}
.answer-en {
  font-size: 28px;
  font-weight: 650;
  color: var(--link);
  overflow-wrap: anywhere;
}
.answer-ru {
  font-size: 26px;
  font-weight: 600;
  color: var(--link);
}
.reveal-enter-active,
.reveal-leave-active {
  transition:
    opacity 0.2s ease,
    transform 0.2s ease;
}
.reveal-enter-from,
.reveal-leave-to {
  opacity: 0;
  transform: translateY(6px);
}
</style>
