<script setup lang="ts">
import { ref } from 'vue'

// Password field with a show/hide toggle (typing on a phone keyboard is error-prone).
defineProps<{ autocomplete: 'current-password' | 'new-password'; placeholder?: string }>()
const model = defineModel<string>({ required: true })
const visible = ref(false)
</script>

<template>
  <span class="password">
    <input
      v-model="model"
      class="input"
      :type="visible ? 'text' : 'password'"
      :autocomplete="autocomplete"
      :placeholder="placeholder"
      autocapitalize="none"
      autocorrect="off"
      spellcheck="false"
      maxlength="128"
    />
    <button type="button" class="toggle" :aria-label="visible ? 'Скрыть пароль' : 'Показать пароль'" @click="visible = !visible">
      {{ visible ? 'Скрыть' : 'Показать' }}
    </button>
  </span>
</template>

<style scoped>
.password {
  position: relative;
  display: block;
}
.input {
  padding-right: 92px;
}
.toggle {
  position: absolute;
  right: 6px;
  top: 50%;
  transform: translateY(-50%);
  padding: 8px 10px;
  font-size: 14px;
  color: var(--link);
}
</style>
