<script setup lang="ts">
const props = withDefaults(
  defineProps<{
    src?: string
    alt?: string
    fallback?: string
    size?: 'sm' | 'md' | 'lg'
  }>(),
  { src: '', alt: '', fallback: '', size: 'md' },
)
</script>

<template>
  <span :class="['ui-avatar', `ui-avatar--${props.size}`]">
    <img v-if="props.src" data-part="image" :src="props.src" :alt="props.alt" class="ui-avatar-image" />
    <span v-else>{{ props.fallback || props.alt.slice(0, 1) }}</span>
  </span>
</template>
