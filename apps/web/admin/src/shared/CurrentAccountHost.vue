<script setup lang="ts">
import { defineAsyncComponent } from 'vue'

const CurrentAccountPage = defineAsyncComponent(() => import('../generated/CurrentAccountPage.generated'))
import { useAccountActions } from '../shared/useAccountActions'

const data = {
  number: 'A-001',
  status: '启用',
  profile_progress_value: 64,
  account_since_value: '2026-11-27',
}

const { refresh, logout, onCommand } = useAccountActions()

function onAction(name: string) {
  const action = name.slice(name.lastIndexOf('.') + 1)
  if (action === '_refresh') refresh()
  else if (action === '_logout') logout()
  else onCommand(name)
}
</script>

<template>
  <CurrentAccountPage :data="data" @action="onAction" />
</template>
