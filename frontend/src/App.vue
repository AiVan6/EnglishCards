<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import TabBar from './components/TabBar.vue'
import AppToast from './components/AppToast.vue'

const route = useRoute()
// Sub-screens (like word selection) have their own back button; the login screen has no tabs.
const showTabs = computed(() => !route.meta.public && route.matched.length > 0 && route.path.split('/').filter(Boolean).length <= 1)
</script>

<template>
  <RouterView v-slot="{ Component }">
    <Transition name="fade" mode="out-in">
      <component :is="Component" />
    </Transition>
  </RouterView>
  <TabBar v-if="showTabs" />
  <AppToast />
</template>
