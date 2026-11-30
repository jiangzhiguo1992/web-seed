<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  ArcElement,
  BarController,
  BarElement,
  CategoryScale,
  Chart as ChartJS,
  Filler,
  Legend,
  LineController,
  LineElement,
  LinearScale,
  PieController,
  PointElement,
  Tooltip,
  type ChartConfiguration,
} from 'chart.js'
import { pieSlices } from './chart-slices'

ChartJS.register(
  LineController,
  BarController,
  PieController,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  BarElement,
  ArcElement,
  Filler,
  Tooltip,
  Legend,
)

export type ChartKind = 'line' | 'bar' | 'area' | 'pie'

export type ChartSeries = {
  label: string
  values: number[]
}

const props = withDefaults(
  defineProps<{
    labels: string[]
    series: ChartSeries[]
    type?: ChartKind
    title?: string
    size?: 'sm' | 'md' | 'lg' | 'fill' | 'screen'
  }>(),
  { type: 'line', title: '', size: 'md' },
)

const canvas = ref<HTMLCanvasElement | null>(null)
let chart: ChartJS | null = null
let observer: MutationObserver | null = null

function cssVar(name: string) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || 'currentColor'
}

function cssColor(index: number) {
  return cssVar(`--color-chart-${(index % 8) + 1}`)
}

function textColor() {
  return cssVar('--color-text-muted')
}

function gridColor() {
  return cssVar('--color-border-default')
}

function buildConfig(): ChartConfiguration | null {
  if (!props.labels.length || !props.series.length) return null
  if (props.type === 'pie') {
    const first = props.series[0]
    const slices = pieSlices(props.labels, first?.values ?? [])
    return {
      type: 'pie',
      data: {
        labels: slices.labels,
        datasets: [
          {
            data: slices.values,
            backgroundColor: slices.labels.map((_, index) =>
              slices.aggregated && index === slices.labels.length - 1 ? cssColor(7) : cssColor(index),
            ),
          },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        animation: false,
        plugins: { legend: { display: true, labels: { color: textColor() } } },
      },
    }
  }

  const line = props.type === 'line' || props.type === 'area'
  return {
    type: line ? 'line' : 'bar',
    data: {
      labels: props.labels,
      datasets: props.series.map((series, index) => ({
        label: series.label,
        data: series.values,
        borderColor: cssColor(index),
        backgroundColor: cssColor(index),
        fill: props.type === 'area',
        tension: 0.3,
      })),
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: false,
      plugins: {
        legend: {
          display: props.series.length > 1,
          labels: { color: textColor() },
        },
      },
      scales: {
        x: { grid: { display: false }, ticks: { color: textColor() } },
        y: {
          beginAtZero: true,
          grid: { color: gridColor() },
          ticks: { color: textColor() },
        },
      },
    },
  }
}

function render() {
  if (!canvas.value) return
  chart?.destroy()
  const config = buildConfig()
  if (!config) {
    chart = null
    return
  }
  chart = new ChartJS(canvas.value, config)
}

onMounted(() => {
  render()
  observer = new MutationObserver(render)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-brand'] })
})

watch(() => [props.type, props.labels, props.series], render, { deep: true })

onBeforeUnmount(() => {
  observer?.disconnect()
  chart?.destroy()
})
</script>

<template>
  <figure :class="['ui-chart', `ui-chart--${props.size}`]">
    <figcaption v-if="props.title" class="ui-text-caption">{{ props.title }}</figcaption>
    <div class="ui-chart-canvas">
      <canvas ref="canvas" aria-hidden="true"></canvas>
    </div>
    <table class="sr-only">
      <caption>{{ props.title || '图表数据' }}</caption>
      <thead>
        <tr>
          <th scope="col">分类</th>
          <th v-for="series in props.series" :key="series.label" scope="col">{{ series.label }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(label, index) in props.labels" :key="label">
          <th scope="row">{{ label }}</th>
          <td v-for="series in props.series" :key="series.label">{{ series.values[index] ?? '' }}</td>
        </tr>
      </tbody>
    </table>
  </figure>
</template>
