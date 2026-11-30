<script setup lang="ts">
import { parseDate, type DateValue } from '@internationalized/date'
import {
  CalendarCell,
  CalendarCellTrigger,
  CalendarGrid,
  CalendarGridBody,
  CalendarGridHead,
  CalendarGridRow,
  CalendarHeadCell,
  CalendarHeading,
  CalendarNext,
  CalendarPrev,
  CalendarRoot,
  PopoverContent,
  PopoverPortal,
  PopoverRoot,
  PopoverTrigger,
} from 'reka-ui'
import { computed, ref } from 'vue'

const props = withDefaults(
  defineProps<{
    modelValue?: string
    label?: string
    min?: string
    max?: string
  }>(),
  { modelValue: '', label: '日期', min: '', max: '' },
)
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const open = ref(false)
const value = computed<DateValue | undefined>(() =>
  props.modelValue ? parseDate(props.modelValue) : undefined,
)
const display = computed(() => props.modelValue || props.label)

function onSelect(next: DateValue | undefined) {
  emit('update:modelValue', next ? next.toString() : '')
  open.value = false
}
</script>

<template>
  <PopoverRoot v-model:open="open">
    <PopoverTrigger as-child>
      <button
        type="button"
        class="ui-button ui-button--secondary ui-button--md"
        :aria-label="props.modelValue ? `${props.label} ${props.modelValue}` : props.label"
      >
        {{ display }}
      </button>
    </PopoverTrigger>
    <PopoverPortal>
      <PopoverContent class="ui-date_picker" align="start" :side-offset="4">
        <CalendarRoot
          v-slot="{ weekDays, grid }"
          :model-value="value"
          :min-value="props.min ? parseDate(props.min) : undefined"
          :max-value="props.max ? parseDate(props.max) : undefined"
          @update:model-value="onSelect"
        >
          <div class="flex items-center justify-between">
            <CalendarPrev class="ui-button ui-button--ghost ui-button--sm" aria-label="上个月">
              ‹
            </CalendarPrev>
            <CalendarHeading class="ui-text-label" />
            <CalendarNext class="ui-button ui-button--ghost ui-button--sm" aria-label="下个月">
              ›
            </CalendarNext>
          </div>
          <CalendarGrid v-for="month in grid" :key="month.value.toString()">
            <CalendarGridHead>
              <CalendarGridRow>
                <CalendarHeadCell v-for="day in weekDays" :key="day">{{ day }}</CalendarHeadCell>
              </CalendarGridRow>
            </CalendarGridHead>
            <CalendarGridBody>
              <CalendarGridRow v-for="(weekDates, index) in month.rows" :key="`week-${index}`">
                <CalendarCell
                  v-for="weekDate in weekDates"
                  :key="weekDate.toString()"
                  :date="weekDate"
                >
                  <CalendarCellTrigger data-part="day" :day="weekDate" :month="month.value" />
                </CalendarCell>
              </CalendarGridRow>
            </CalendarGridBody>
          </CalendarGrid>
        </CalendarRoot>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
