<script setup lang="ts">
import { haptic } from '../telegram'

const tabs = [
  { to: '/dictionary', label: 'Словарь', icon: 'book' },
  { to: '/cards', label: 'Карточки', icon: 'cards' },
  { to: '/profile', label: 'Кабинет', icon: 'user' },
] as const
</script>

<template>
  <nav class="tabbar">
    <RouterLink v-for="tab in tabs" :key="tab.to" :to="tab.to" class="tab" active-class="active" @click="haptic.select()">
      <svg viewBox="0 0 24 24" width="26" height="26" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <template v-if="tab.icon === 'book'">
          <path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v15H6.5A2.5 2.5 0 0 0 4 20.5z" />
          <path d="M4 20.5A2.5 2.5 0 0 0 6.5 23H20v-5" />
          <path d="M9 8h7M9 11.5h5" />
        </template>
        <template v-else-if="tab.icon === 'cards'">
          <rect x="7" y="3" width="13" height="16" rx="3" />
          <path d="M4 7.5V18a3 3 0 0 0 3 3h8" />
        </template>
        <template v-else>
          <circle cx="12" cy="8" r="4" />
          <path d="M4 21c1.2-4 4.3-6 8-6s6.8 2 8 6" />
        </template>
      </svg>
      <span>{{ tab.label }}</span>
    </RouterLink>
  </nav>
</template>

<style scoped>
.tabbar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 20;
  display: flex;
  height: calc(var(--tabbar-h) + var(--safe-bottom));
  padding-bottom: var(--safe-bottom);
  background: color-mix(in srgb, var(--surface) 88%, transparent);
  backdrop-filter: blur(16px);
  -webkit-backdrop-filter: blur(16px);
  border-top: 0.5px solid var(--separator);
}
.tab {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  font-size: 11px;
  font-weight: 500;
  color: var(--hint);
  text-decoration: none;
  transition: color 0.15s ease;
}
.tab.active {
  color: var(--link);
}
.tab svg {
  transition: transform 0.15s ease;
}
.tab:active svg {
  transform: scale(0.9);
}
</style>
