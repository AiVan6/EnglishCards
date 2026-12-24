// Short vibrations for feedback on supported devices (Android). Silently ignored elsewhere (iOS Safari).
function vibrate(pattern: number | number[]) {
  try {
    navigator.vibrate?.(pattern)
  } catch {
    // vibrate may throw before the first user interaction
  }
}

export const haptic = {
  tap: () => vibrate(10),
  select: () => vibrate(5),
  success: () => vibrate([12, 40, 12]),
  warning: () => vibrate(25),
  error: () => vibrate([30, 50, 30]),
}
