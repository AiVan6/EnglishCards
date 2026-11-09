import { createApp } from 'vue'
import { createRouter, createWebHashHistory } from 'vue-router'
import App from './App.vue'
import { initTelegram } from './telegram'
import './styles/main.css'

initTelegram()

const router = createRouter({
  // Hash history: works behind any static server and with Telegram's launch URL parameters.
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/cards' },
    { path: '/dictionary', component: () => import('./views/DictionaryView.vue') },
    { path: '/cards', component: () => import('./views/CardsView.vue') },
    { path: '/profile', component: () => import('./views/ProfileView.vue') },
    { path: '/profile/words', component: () => import('./views/WordSelectView.vue') },
    { path: '/:pathMatch(.*)*', redirect: '/cards' },
  ],
})

createApp(App).use(router).mount('#app')
