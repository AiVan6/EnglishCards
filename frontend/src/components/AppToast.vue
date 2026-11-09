<script setup lang="ts">
import { useToast } from '../composables/useToast'

const { message, kind } = useToast()
</script>

<template>
  <Transition name="toast">
    <div v-if="message" class="toast" :class="kind" role="status">{{ message }}</div>
  </Transition>
</template>

<style scoped>
.toast {
  position: fixed;
  z-index: 100;
  left: 16px;
  right: 16px;
  top: calc(12px + env(safe-area-inset-top, 0px));
  max-width: 480px;
  margin: 0 auto;
  padding: 14px 16px;
  border-radius: 14px;
  background: var(--text);
  color: var(--surface);
  font-size: 15px;
  box-shadow: var(--shadow);
  text-align: center;
}
.toast.error {
  background: var(--danger);
  color: #fff;
}
.toast-enter-active,
.toast-leave-active {
  transition:
    transform 0.25s ease,
    opacity 0.25s ease;
}
.toast-enter-from,
.toast-leave-to {
  transform: translateY(-16px);
  opacity: 0;
}
</style>
