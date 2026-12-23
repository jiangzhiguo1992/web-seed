<script setup lang="ts">
import { computed, onBeforeUnmount, watch } from 'vue'
import CommonToastPage from '../generated/CommonToastPage.generated'
import { closeCommonToast, commonToast } from './common-toast'

const current = computed(() => commonToast.items[0] ?? null)

let timer: ReturnType<typeof setTimeout> | undefined
let paused = false

function clearTimer() {
  if (timer !== undefined) {
    clearTimeout(timer)
    timer = undefined
  }
}

function scheduleClose() {
  clearTimer()
  if (!current.value || paused) return
  timer = setTimeout(closeCommonToast, 5000)
}

function pauseClose() {
  paused = true
  clearTimer()
}

function resumeClose() {
  paused = false
  scheduleClose()
}

function onAction(action: string) {
  if (action.endsWith('actions._close') || action === '_close') closeCommonToast()
}

watch(() => current.value?.id, () => {
  paused = false
  scheduleClose()
})

onBeforeUnmount(clearTimer)
</script>

<template>
  <CommonToastPage
    v-if="current"
    role="status"
    aria-live="polite"
    :data="{ message: current.message, tone: current.tone }"
    :guards="{}"
    @action="onAction"
    @mouseenter="pauseClose"
    @mouseleave="resumeClose"
  />
</template>
