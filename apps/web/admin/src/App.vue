<script setup lang="ts">
import { Button } from '@webseed/ui-kit'
</script>

<template>
  <main class="ui-page p-8">
    <h1 class="ui-text-heading-1">web-seed admin</h1>
    <p class="ui-text-body-sm text-text-muted mt-2">
      管理端骨架：路由、布局、共享 UI 与设计样式契约已就位。
    </p>
    <div class="mt-4 flex flex-wrap gap-2">
      <Button intent="primary">Primary</Button>
      <Button intent="secondary">Secondary</Button>
      <Button intent="ghost">Ghost</Button>
      <Button intent="danger" disabled>Disabled</Button>
    </div>
  </main>
</template>
