<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import { useBackButton } from '../telegram'

const props = defineProps<{ open: boolean; title: string }>()
const emit = defineEmits<{ close: [] }>()

let releaseBack: (() => void) | null = null
watch(
  () => props.open,
  (open) => {
    releaseBack?.()
    releaseBack = open ? useBackButton(() => emit('close')) : null
    document.body.style.overflow = open ? 'hidden' : ''
  },
)
onBeforeUnmount(() => {
  releaseBack?.()
  document.body.style.overflow = ''
})
</script>

<template>
  <Teleport to="body">
    <Transition name="sheet">
      <div v-if="open" class="overlay" @click.self="emit('close')">
        <div class="sheet" role="dialog" :aria-label="title">
          <div class="grabber" />
          <div class="head">
            <h2>{{ title }}</h2>
            <button type="button" class="close" aria-label="Закрыть" @click="emit('close')">✕</button>
          </div>
          <slot />
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 50;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  background: rgba(0, 0, 0, 0.4);
}
.sheet {
  width: 100%;
  max-width: 560px;
  max-height: 92dvh;
  overflow-y: auto;
  background: var(--surface);
  border-radius: 22px 22px 0 0;
  padding: 8px 16px calc(20px + env(safe-area-inset-bottom, 0px));
}
.grabber {
  width: 40px;
  height: 5px;
  border-radius: 3px;
  background: var(--separator);
  margin: 0 auto 8px;
}
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}
.head h2 {
  margin: 0;
  font-size: 20px;
}
.close {
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: var(--bg);
  color: var(--hint);
  font-size: 15px;
}
.sheet-enter-active,
.sheet-leave-active {
  transition: background 0.25s ease;
}
.sheet-enter-active .sheet,
.sheet-leave-active .sheet {
  transition: transform 0.3s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.sheet-enter-from,
.sheet-leave-to {
  background: transparent;
}
.sheet-enter-from .sheet,
.sheet-leave-to .sheet {
  transform: translateY(100%);
}
</style>
