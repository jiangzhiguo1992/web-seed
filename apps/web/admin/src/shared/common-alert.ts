import { reactive } from 'vue'

export type CommonAlertTone = 'default' | 'success' | 'warning' | 'error'

export type CommonAlertItem = {
  id: number
  message: string
  tone: CommonAlertTone
}

export const commonAlert = reactive<{ sequence: number; items: CommonAlertItem[] }>({
  sequence: 0,
  items: [],
})

export function openCommonAlert(message: string, tone: CommonAlertTone = 'default') {
  commonAlert.sequence += 1
  commonAlert.items.push({ id: commonAlert.sequence, message, tone })
}

export function closeCommonAlert(id?: number) {
  if (id === undefined) {
    commonAlert.items.shift()
    return
  }
  const index = commonAlert.items.findIndex((item) => item.id === id)
  if (index >= 0) commonAlert.items.splice(index, 1)
}
