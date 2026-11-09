<script setup lang="ts">
import type { Word } from '../api/types'
import SpeakButton from './SpeakButton.vue'

defineProps<{ word: Word }>()
defineEmits<{ edit: [] }>()
</script>

<template>
  <div class="item" :class="{ excluded: !word.included }" role="button" tabindex="0" @click="$emit('edit')" @keydown.enter="$emit('edit')">
    <div class="text">
      <div class="english" lang="en">{{ word.english }}</div>
      <div v-if="word.transcription" class="transcription">{{ word.transcription }}</div>
      <div class="translation">{{ word.translation }}</div>
      <div v-if="word.status === 'learned' || !word.included" class="badges">
        <span v-if="word.status === 'learned'" class="badge learned">выучено</span>
        <span v-if="!word.included" class="badge">не в обучении</span>
      </div>
    </div>
    <SpeakButton :text="word.english" />
  </div>
</template>

<style scoped>
.item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  cursor: pointer;
  transition: background 0.15s ease;
}
.item:active {
  background: var(--bg);
}
.item + .item {
  border-top: 0.5px solid var(--separator);
}
.text {
  flex: 1;
  min-width: 0;
}
.english {
  font-size: 21px;
  font-weight: 650;
  letter-spacing: -0.01em;
  overflow-wrap: anywhere;
}
.transcription {
  font-size: 14px;
  color: var(--hint);
  margin-top: 1px;
}
.translation {
  font-size: 16px;
  margin-top: 3px;
  overflow-wrap: anywhere;
}
.excluded .english,
.excluded .translation {
  opacity: 0.5;
}
.badges {
  display: flex;
  gap: 6px;
  margin-top: 6px;
}
.badge {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 8px;
  background: var(--bg);
  color: var(--hint);
}
.badge.learned {
  background: var(--success-soft);
  color: var(--success);
}
</style>
