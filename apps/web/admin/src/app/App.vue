<script setup lang="ts">
import { computed } from 'vue'
import AppLayout from './layouts/AppLayout.vue'
import AuthLayout from './layouts/AuthLayout.vue'
import { useAdminRoute } from './router'

const route = useAdminRoute()
const layout = computed(() => (route.value.layout === 'auth' ? AuthLayout : AppLayout))
</script>

<template>
  <component :is="layout">
    <component :is="route.component" />
  </component>
</template>
