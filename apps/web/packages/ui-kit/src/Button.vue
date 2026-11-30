<script setup lang="ts">
import { cva } from 'class-variance-authority'

// 视觉来自 _meta/_styles.yaml 的 button recipe；组件只选择 variant 与 size。
// 注意：不要写成 defineProps<VariantProps<typeof button>>()。
// Vue 3.5 的 SFC 编译器无法解析 cva 的复杂条件类型，必须使用显式联合类型。
const button = cva('ui-button', {
  variants: {
    intent: {
      default: 'ui-button--default',
      primary: 'ui-button--primary',
      secondary: 'ui-button--secondary',
      support: 'ui-button--support',
      accent: 'ui-button--accent',
      danger: 'ui-button--danger',
      ghost: 'ui-button--ghost',
      link: 'ui-button--link',
    },
    size: {
      sm: 'ui-button--sm',
      md: 'ui-button--md',
      lg: 'ui-button--lg',
      xl: 'ui-button--xl',
    },
  },
  defaultVariants: { intent: 'primary', size: 'md' },
})

const props = withDefaults(
  defineProps<{
    intent?: 'default' | 'primary' | 'secondary' | 'support' | 'accent' | 'danger' | 'ghost' | 'link'
    size?: 'sm' | 'md' | 'lg' | 'xl'
    type?: 'button' | 'submit' | 'reset'
    disabled?: boolean
  }>(),
  { intent: 'primary', size: 'md', type: 'button', disabled: false },
)
</script>

<template>
  <button
    :class="button({ intent: props.intent, size: props.size })"
    :type="props.type"
    :disabled="props.disabled"
  >
    <slot />
  </button>
</template>
