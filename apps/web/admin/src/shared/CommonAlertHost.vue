<script setup lang="ts">
import CommonAlertPage from '../generated/CommonAlertPage.generated'
import { closeCommonAlert, commonAlert } from './common-alert'

function onAction(action: string, id: number) {
  if (action.endsWith('actions.close') || action === 'close') closeCommonAlert(id)
}
</script>

<template>
  <div v-if="commonAlert.items.length > 0" data-testid="common-alert-stack" aria-live="assertive">
    <CommonAlertPage
      v-for="item in commonAlert.items"
      :key="item.id"
      role="alertdialog"
      :data="{ message: item.message, tone: item.tone }"
      :guards="{}"
      @action="(action: string) => onAction(action, item.id)"
    />
  </div>
</template>
