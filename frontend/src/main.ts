import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import { ensureSession, setSessionExpiredHandler } from './auth/session'
import { registerServiceWorker, syncPush } from './push'
import './styles/main.css'

declare module 'vue-router' {
  interface RouteMeta {
    /** Available without signing in. */
    public?: boolean
  }
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/cards' },
    { path: '/login', component: () => import('./views/LoginView.vue'), meta: { public: true } },
    { path: '/register', component: () => import('./views/RegisterView.vue'), meta: { public: true } },
    { path: '/auth/telegram', component: () => import('./views/TelegramCallbackView.vue'), meta: { public: true } },
    { path: '/dictionary', component: () => import('./views/DictionaryView.vue') },
    { path: '/cards', component: () => import('./views/CardsView.vue') },
    { path: '/profile', component: () => import('./views/ProfileView.vue') },
    { path: '/profile/words', component: () => import('./views/WordSelectView.vue') },
    { path: '/:pathMatch(.*)*', redirect: '/cards' },
  ],
})

let pushSynced = false

router.beforeEach(async (to) => {
  const status = await ensureSession()
  // 'offline': keep the user in the app; requests will show a connection error and retry later.
  if (status === 'none' && !to.meta.public) {
    return { path: '/login', query: to.fullPath !== '/cards' ? { next: to.fullPath } : undefined }
  }
  if (status === 'active') {
    if (to.meta.public) return '/cards' // already signed in: no login/registration screens
    if (!pushSynced) {
      pushSynced = true
      void syncPush()
    }
  }
})

// The session ended (expired, revoked or logged out in another tab): start over from a clean state.
setSessionExpiredHandler(() => {
  if (router.currentRoute.value.meta.public) return
  window.location.replace('/login')
})

registerServiceWorker()
createApp(App).use(router).mount('#app')
