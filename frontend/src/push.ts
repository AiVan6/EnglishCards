// Web Push reminders for this device.
import { api } from './api/client'

export type PushState =
  | 'unsupported' // the browser has no Web Push
  | 'needs-install' // iOS: push works only for an app added to the Home Screen
  | 'denied' // the user blocked notifications in browser settings
  | 'off'
  | 'on'

const isIOS = /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)

export const isStandalone =
  window.matchMedia('(display-mode: standalone)').matches ||
  (navigator as Navigator & { standalone?: boolean }).standalone === true

const supported = 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window

export function registerServiceWorker() {
  if (!('serviceWorker' in navigator)) return
  navigator.serviceWorker.register('/sw.js').catch((err) => console.warn('service worker:', err))
}

async function currentSubscription(): Promise<PushSubscription | null> {
  if (!supported) return null
  const reg = await navigator.serviceWorker.ready
  return reg.pushManager.getSubscription()
}

export async function pushState(): Promise<PushState> {
  if (!supported) return isIOS && !isStandalone ? 'needs-install' : 'unsupported'
  if (Notification.permission === 'denied') return 'denied'
  return (await currentSubscription()) ? 'on' : 'off'
}

function toServer(sub: PushSubscription): PushSubscriptionJSON {
  const json = sub.toJSON()
  return { endpoint: json.endpoint, keys: json.keys }
}

/** Asks for permission and subscribes this device. Must be called from a user gesture (tap). */
export async function enablePush(): Promise<PushState> {
  if (!supported) return pushState()
  const permission = await Notification.requestPermission()
  if (permission !== 'granted') return permission === 'denied' ? 'denied' : 'off'

  const reg = await navigator.serviceWorker.ready
  let sub = await reg.pushManager.getSubscription()
  if (!sub) {
    const { public_key } = await api.pushKey()
    sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: base64UrlToBytes(public_key),
    })
  }
  await api.pushSubscribe(toServer(sub))
  return 'on'
}

export async function disablePush(): Promise<PushState> {
  const sub = await currentSubscription()
  if (sub) {
    await api.pushUnsubscribe(sub.endpoint).catch(() => {})
    await sub.unsubscribe().catch(() => false)
  }
  return pushState()
}

/** Re-sends the existing subscription (the server may have dropped it, or another account used this device). */
export async function syncPush() {
  const sub = await currentSubscription().catch(() => null)
  if (sub && Notification.permission === 'granted') await api.pushSubscribe(toServer(sub)).catch(() => {})
}

function base64UrlToBytes(s: string): Uint8Array<ArrayBuffer> {
  const pad = '='.repeat((4 - (s.length % 4)) % 4)
  const raw = atob((s + pad).replace(/-/g, '+').replace(/_/g, '/'))
  const out = new Uint8Array(new ArrayBuffer(raw.length))
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
  return out
}
