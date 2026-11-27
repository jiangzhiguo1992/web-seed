import { reactive } from 'vue'

export type ToastTone = 'default' | 'info' | 'success' | 'warning' | 'error'

export type ToastItem = {
  id: number
  message: string
  tone: ToastTone
}

type TimerState = {
  timer: ReturnType<typeof setTimeout> | null
  remaining: number
  startedAt: number
}

const state = reactive<{ items: ToastItem[] }>({ items: [] })
const timers = new Map<number, TimerState>()
let nextID = 1

function startTimer(id: number, duration: number) {
  if (duration <= 0) return
  const timer = setTimeout(() => dismissToast(id), duration)
  timers.set(id, { timer, remaining: duration, startedAt: Date.now() })
}

export function toast(message: string, tone: ToastTone = 'default', duration = 5000) {
  const id = nextID++
  state.items.push({ id, message, tone })
  startTimer(id, duration)
  return id
}

export function pauseToast(id: number) {
  const timer = timers.get(id)
  if (!timer || !timer.timer) return
  clearTimeout(timer.timer)
  timer.remaining = Math.max(0, timer.remaining - (Date.now() - timer.startedAt))
  timer.timer = null
}

export function resumeToast(id: number) {
  const timer = timers.get(id)
  if (!timer || timer.timer) return
  if (timer.remaining <= 0) {
    dismissToast(id)
    return
  }
  startTimer(id, timer.remaining)
}

export function dismissToast(id: number) {
  const timer = timers.get(id)
  if (timer?.timer) clearTimeout(timer.timer)
  timers.delete(id)
  const index = state.items.findIndex((item) => item.id === id)
  if (index >= 0) {
    state.items.splice(index, 1)
  }
}

export function useToast() {
  return {
    items: state.items,
    toast,
    pause: pauseToast,
    resume: resumeToast,
    dismiss: dismissToast,
  }
}
