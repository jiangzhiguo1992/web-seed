<script setup lang="ts">
defineProps<{ title: string; contractId: string; summary?: string }>()
</script>

<template>
  <section class="ui-page p-8">
    <header>
      <h1 class="ui-text-heading-1">{{ title }}</h1>
      <p class="ui-text-body-sm text-text-muted mt-2">{{ contractId }}</p>
    </header>
    <div class="ui-section ui-section--card mt-6">
      <p class="ui-text-body-sm text-text-muted">
        {{ summary ?? '实现边界已建立，等待按页面契约 sources/actions/ui 接入真实数据与交互。' }}
      </p>
      <slot />
    </div>
  </section>
</template>
