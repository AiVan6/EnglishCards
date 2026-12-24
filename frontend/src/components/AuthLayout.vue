<script setup lang="ts">
// Frame of the sign-in and registration screens: logo, a card with the form, and a footer link.
defineProps<{ title: string; lead?: string }>()
</script>

<template>
  <main class="auth">
    <div class="brand">
      <img src="/icons/icon-192.png" alt="" class="logo" width="64" height="64" />
      <div class="app-name">Английские карточки</div>
    </div>
    <div class="card">
      <h1>{{ title }}</h1>
      <p v-if="lead" class="lead">{{ lead }}</p>
      <slot />
    </div>
    <p class="switch"><slot name="footer" /></p>
  </main>
</template>

<style scoped>
.auth {
  min-height: 100dvh;
  max-width: 420px;
  margin: 0 auto;
  padding: calc(var(--safe-top) + 32px) 16px calc(var(--safe-bottom) + 24px);
  display: flex;
  flex-direction: column;
}
.brand {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  margin-bottom: 22px;
}
.logo {
  border-radius: 16px;
  box-shadow: var(--shadow);
}
.app-name {
  font-size: 15px;
  font-weight: 600;
  color: var(--hint);
}
.card {
  background: var(--surface);
  border-radius: var(--radius);
  padding: 22px 18px;
  box-shadow: var(--shadow);
}
h1 {
  font-size: 24px;
  letter-spacing: -0.02em;
  margin: 0 0 6px;
}
.lead {
  color: var(--hint);
  font-size: 15px;
  margin: 0 0 18px;
}
.switch {
  text-align: center;
  color: var(--hint);
  font-size: 15px;
  margin: 20px 0 0;
}
.switch :deep(a) {
  color: var(--link);
  font-weight: 600;
  text-decoration: none;
  padding: 8px 4px;
}
/* Shared by the forms inside. */
:deep(.field-hint) {
  display: block;
  font-size: 12px;
  color: var(--hint);
  margin: 6px 4px 0;
}
:deep(.form-error) {
  color: var(--danger);
  font-size: 14px;
  margin: -4px 4px 14px;
}
</style>
