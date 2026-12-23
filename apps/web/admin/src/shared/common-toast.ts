import { reactive } from 'vue'

export type CommonToastTone = 'default' | 'success' | 'warning' | 'error'

export type CommonToastItem = {
  id: number
  message: string
  tone: CommonToastTone
}

export const commonToast = reactive<{ sequence: number; items: CommonToastItem[] }>({
  sequence: 0,
  items: [],
})

export function openCommonToast(message: string, tone: CommonToastTone = 'default') {
  commonToast.sequence += 1
  commonToast.items.push({ id: commonToast.sequence, message, tone })
}

export function closeCommonToast() {
  commonToast.items.shift()
}
