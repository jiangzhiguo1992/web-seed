<script setup lang="ts">
import { ref } from 'vue'
import ConditionalProbePage from './ConditionalProbePage.generated'

const state = ref('')
const data = { title: '条件布局标题' }
</script>

<template>
  <div>
    <button type="button" @click="state = 'loading'">加载态</button>
    <button type="button" @click="state = ''">默认态</button>
    <ConditionalProbePage :data="data" :state="state" />
  </div>
</template>
