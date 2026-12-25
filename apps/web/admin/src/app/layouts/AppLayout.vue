<script setup lang="ts">
import { navigate } from '../router'

const links = [
  { href: '/account', label: '账号' },
  { href: '/dictionary', label: '字典' },
  { href: '/me', label: '当前账号' },
]

function go(event: MouseEvent, href: string): void {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  navigate(href)
}
</script>

<template>
  <div class="ui-page min-h-screen p-4">
    <header class="ui-section ui-section--card flex flex-wrap items-center justify-between gap-4">
      <strong class="ui-text-heading-2">web-seed admin</strong>
      <nav class="flex flex-wrap items-center gap-4" aria-label="主导航">
        <a
          v-for="link in links"
          :key="link.href"
          :href="link.href"
          class="ui-text-body-sm"
          @click="go($event, link.href)"
        >
          {{ link.label }}
        </a>
      </nav>
    </header>
    <slot />
  </div>
</template>
