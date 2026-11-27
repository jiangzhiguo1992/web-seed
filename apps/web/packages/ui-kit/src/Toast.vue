<script setup lang="ts">
import { useToast } from './toast'

const { items, dismiss, pause, resume } = useToast()
</script>

<template>
  <div class="ui-toast-viewport" aria-live="polite" aria-atomic="false">
    <div
      v-for="item in items"
      :key="item.id"
      :class="['ui-toast', `ui-toast--${item.tone}`]"
      role="status"
      @mouseenter="pause(item.id)"
      @mouseleave="resume(item.id)"
      @focusin="pause(item.id)"
      @focusout="resume(item.id)"
    >
      <span class="ui-toast-message">{{ item.message }}</span>
      <button
        type="button"
        class="ui-toast-close"
        aria-label="关闭提示"
        @click="dismiss(item.id)"
      >
        ×
      </button>
    </div>
  </div>
</template>
