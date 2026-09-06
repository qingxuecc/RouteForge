<script setup lang="ts">
import { NCard } from 'naive-ui'
import { useRoute } from 'vue-router'
const route = useRoute()
</script>

<template>
  <NCard class="placeholder-card">
    <h2>{{ route.meta.title }}</h2>
    <p>模块入口已经纳入统一导航；相关配置、ChangeSet 与运行状态将在此页面提供。</p>
  </NCard>
</template>
