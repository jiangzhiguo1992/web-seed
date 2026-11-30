export const MAX_PIE_SLICES = 8

export interface PieSlices {
  labels: string[]
  values: number[]
  aggregated: boolean
}

// 饼图分类色上限 8；超过时保留最大的 7 个，其余聚合为“其他”。
export function pieSlices(labels: string[], values: number[]): PieSlices {
  if (labels.length <= MAX_PIE_SLICES) {
    return { labels, values, aggregated: false }
  }
  const pairs = labels.map((label, index) => ({ label, value: values[index] ?? 0 }))
  pairs.sort((a, b) => b.value - a.value)
  const head = pairs.slice(0, MAX_PIE_SLICES - 1)
  const tail = pairs.slice(MAX_PIE_SLICES - 1)
  return {
    labels: [...head.map((item) => item.label), '其他'],
    values: [...head.map((item) => item.value), tail.reduce((sum, item) => sum + item.value, 0)],
    aggregated: true,
  }
}
