<script setup lang="ts">
import {
  Button,
  CommandPalette,
  DatePicker,
  Progress,
  Spinner,
  Switch,
  Tabs,
  Toast,
} from '@webseed/ui-kit'
import type { TabItem } from '@webseed/ui-kit'
import { onMounted, onUnmounted, ref } from 'vue'
import { useAccountActions } from '../shared/useAccountActions'

const tab = ref('overview')
const tabs: TabItem[] = [
  { value: 'overview', label: '概览' },
  { value: 'security', label: '安全' },
]

const commandOpen = ref(false)
const { commands, refresh, logout, onCommand } = useAccountActions()

const since = ref('2026-11-27')
const notify = ref(true)

function onKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    commandOpen.value = true
  }
}
onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <main class="ui-page p-8">
    <header class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="ui-text-heading-1">当前账号</h1>
        <p class="ui-text-body-sm text-text-muted mt-2">
          认证状态通过 cap.services.token.verify 获取。
        </p>
      </div>
    </header>

    <section class="mt-4 grid gap-4">
      <div class="ui-detail ui-detail--default">
        <div>
          <span class="ui-text-label">账号</span>
          <div class="ui-render-code">A-001</div>
        </div>
        <div>
          <span class="ui-text-label">状态</span>
          <span class="ui-render-badge">启用</span>
        </div>
      </div>

      <Tabs v-model="tab" :tabs="tabs" />
      <p class="ui-text-body-sm">当前视图：{{ tab }}</p>

      <div class="flex flex-wrap items-center gap-4">
        <Button intent="secondary" @click="commandOpen = true">命令面板</Button>
        <CommandPalette v-model:open="commandOpen" :items="commands" @select="onCommand" />
        <DatePicker v-model="since" label="日期" min="2020-01-01" max="2030-12-31" />
        <Switch v-model="notify" label="通知" />
        <Progress :value="64" />
        <Spinner />
      </div>

      <div class="flex gap-2">
        <Button intent="secondary" @click="refresh">刷新 JWT</Button>
        <Button intent="danger" @click="logout">退出登录</Button>
      </div>
    </section>

    <Toast />
  </main>
</template>
