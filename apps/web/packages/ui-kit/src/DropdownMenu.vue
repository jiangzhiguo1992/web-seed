<script setup lang="ts">
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from 'reka-ui'

export interface DropdownMenuItemDef {
  label: string
  value: string
  disabled?: boolean
}

const props = withDefaults(
  defineProps<{ items: DropdownMenuItemDef[]; label?: string }>(),
  { label: '菜单' },
)
const emit = defineEmits<{ select: [value: string] }>()
</script>

<template>
  <DropdownMenuRoot>
    <DropdownMenuTrigger as-child>
      <slot name="trigger">
        <button type="button" class="ui-button ui-button--secondary ui-button--md">
          {{ props.label }}
        </button>
      </slot>
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent class="ui-dropdown_menu ui-dropdown_menu--default">
        <DropdownMenuItem
          v-for="item in props.items"
          data-part="item"
          :key="item.value"
          :disabled="item.disabled"
          class="ui-dropdown-menu-item"
          @select="emit('select', item.value)"
        >
          {{ item.label }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>
