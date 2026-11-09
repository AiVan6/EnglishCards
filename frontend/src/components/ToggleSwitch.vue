<script setup lang="ts">
import { haptic } from '../telegram'

defineProps<{ disabled?: boolean; label?: string }>()
const model = defineModel<boolean>({ required: true })

function toggle() {
  model.value = !model.value
  haptic.select()
}
</script>

<template>
  <button
    type="button"
    role="switch"
    class="switch"
    :class="{ on: model }"
    :aria-checked="model"
    :aria-label="label"
    :disabled="disabled"
    @click.stop="toggle"
  >
    <span class="knob" />
  </button>
</template>

<style scoped>
.switch {
  position: relative;
  flex-shrink: 0;
  width: 51px;
  height: 31px;
  border-radius: 31px;
  background: var(--separator);
  transition: background 0.2s ease;
}
.switch.on {
  background: var(--accent);
}
.switch:disabled {
  opacity: 0.5;
}
.knob {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 27px;
  height: 27px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 2px 6px rgba(0, 0, 0, 0.2);
  transition: transform 0.2s ease;
}
.switch.on .knob {
  transform: translateX(20px);
}
</style>
