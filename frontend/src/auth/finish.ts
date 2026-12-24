import type { RouteLocationNormalizedLoaded, Router } from 'vue-router'

/** After signing in, return to the page the user originally opened (only same-app paths). */
export function goAfterAuth(router: Router, route: RouteLocationNormalizedLoaded) {
  const next = route.query.next
  const safe = typeof next === 'string' && next.startsWith('/') && !next.startsWith('//') ? next : '/cards'
  return router.replace(safe)
}
