<script setup lang="ts">
import { computed } from 'vue'
import { useSpeech } from '../composables/useSpeech'

const props = withDefaults(defineProps<{ text: string; size?: 'md' | 'lg' }>(), { size: 'md' })
const { available, speakingText, speak } = useSpeech()
const active = computed(() => speakingText.value === props.text)
</script>

<template>
  <button
    type="button"
    class="speak"
    :class="[size, { active, unavailable: !available }]"
    :aria-label="available ? `Произнести ${text}` : 'Озвучка недоступна на этом устройстве'"
    :title="available ? 'Произношение' : 'Озвучка недоступна на этом устройстве'"
    @click.stop="speak(text)"
  >
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <path d="M11 5 6 9H3v6h3l5 4z" fill="currentColor" stroke-width="1.5" />
      <path d="M15.5 8.5a5 5 0 0 1 0 7" />
      <path v-if="available" d="M18.5 5.5a9 9 0 0 1 0 13" />
      <path v-else d="m17 10 4 4m0-4-4 4" />
    </svg>
  </button>
</template>

<style scoped>
.speak {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  background: var(--accent-soft);
  color: var(--link);
  transition:
    transform 0.12s ease,
    background 0.15s ease;
}
.speak.md {
  width: 44px;
  height: 44px;
}
.speak.md svg {
  width: 22px;
  height: 22px;
}
.speak.lg {
  width: 60px;
  height: 60px;
}
.speak.lg svg {
  width: 28px;
  height: 28px;
}
.speak:active {
  transform: scale(0.92);
}
.speak.active {
  background: var(--accent);
  color: var(--accent-text);
}
.speak.unavailable {
  opacity: 0.45;
}
</style>
