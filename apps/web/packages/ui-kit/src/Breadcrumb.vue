<script setup lang="ts">
export interface BreadcrumbItem {
  label: string
  href?: string
}

const props = withDefaults(
  defineProps<{ items: BreadcrumbItem[]; label?: string }>(),
  { label: '面包屑' },
)
</script>

<template>
  <nav :aria-label="props.label">
    <ol class="ui-breadcrumb ui-breadcrumb--default">
      <li v-for="(item, index) in props.items" data-part="item" :key="item.label">
        <a v-if="item.href" :href="item.href">{{ item.label }}</a>
        <span v-else :aria-current="index === props.items.length - 1 ? 'page' : undefined">
          {{ item.label }}
        </span>
      </li>
    </ol>
  </nav>
</template>
