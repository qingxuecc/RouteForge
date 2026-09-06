<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { NCard, NGrid, NGridItem, NStatistic } from 'naive-ui'
import DockerOverview from '../components/DockerOverview.vue'
import ZoneOverview from '../components/ZoneOverview.vue'
import { useNetworkStore } from '../stores/network'

const network = useNetworkStore()
const { status, generation, dockerInventory, zoneOverview } = storeToRefs(network)
</script>

<template>
  <NGrid cols="1 s:2 l:4" responsive="screen" :x-gap="12" :y-gap="12">
    <NGridItem><NCard size="small"><NStatistic label="配置版本" :value="generation" /></NCard></NGridItem>
    <NGridItem><NCard size="small"><NStatistic label="发现接口" :value="status?.interfaces ?? 0" /></NCard></NGridItem>
    <NGridItem><NCard size="small"><NStatistic label="待处理绑定" :value="status?.missingBindings ?? 0" /></NCard></NGridItem>
    <NGridItem><NCard size="small"><NStatistic label="活动变更" :value="status?.activeChangeSet ? 1 : 0" /></NCard></NGridItem>
  </NGrid>
  <DockerOverview :inventory="dockerInventory" />
  <ZoneOverview :overview="zoneOverview" />
</template>
