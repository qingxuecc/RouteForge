<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { storeToRefs } from 'pinia'
import { NAlert, NCard, NTag } from 'naive-ui'

import MetricSparkline from '../components/MetricSparkline.vue'
import { useMetricStore } from '../features/metrics/store'

const store = useMetricStore()
const { samples, latest, connected, error } = storeToRefs(store)
const cpu = computed(() => samples.value.map((sample) => sample.cpuPercent))
const memory = computed(() => samples.value.map((sample) => sample.memoryTotalBytes ? sample.memoryUsedBytes / sample.memoryTotalBytes * 100 : 0))
const load = computed(() => samples.value.map((sample) => sample.load1))
const conntrack = computed(() => samples.value.map((sample) => sample.conntrackEntries))
const interfaces = computed(() => Object.entries(latest.value?.interfaces ?? {}).sort(([left], [right]) => left.localeCompare(right)))
const wanLatency = computed(() => Object.entries(latest.value?.wanLatencyMillis ?? {}).sort(([left], [right]) => left.localeCompare(right)))
const bytes = (value: number): string => value >= 1024 * 1024 ? `${(value / 1024 / 1024).toFixed(1)} MiB/s` : `${(value / 1024).toFixed(1)} KiB/s`

onMounted(async () => { await store.load(); store.start() })
onBeforeUnmount(() => store.stop())
</script>

<template>
  <div class="section-heading"><div><h2>实时性能</h2><p>5 秒样本仅保存在内存 15 分钟；一分钟聚合保留 24 小时，重启后清空。</p></div><NTag :type="connected ? 'success' : 'warning'">{{ connected ? '实时连接' : '正在重连' }}</NTag></div>
  <NAlert v-if="error" type="warning" :title="error" />
  <div class="metric-grid">
    <NCard size="small"><small>CPU</small><strong>{{ (latest?.cpuPercent ?? 0).toFixed(1) }}%</strong><MetricSparkline :values="cpu" label="CPU 使用率" unit="%" /></NCard>
    <NCard size="small"><small>内存</small><strong>{{ (memory.at(-1) ?? 0).toFixed(1) }}%</strong><MetricSparkline :values="memory" label="内存使用率" unit="%" /></NCard>
    <NCard size="small"><small>1 分钟负载</small><strong>{{ (latest?.load1 ?? 0).toFixed(2) }}</strong><MetricSparkline :values="load" label="系统负载" /></NCard>
    <NCard size="small"><small>Conntrack</small><strong>{{ latest?.conntrackEntries ?? 0 }}</strong><MetricSparkline :values="conntrack" label="连接跟踪条目" /></NCard>
  </div>
  <section class="metric-details">
    <NCard title="接口吞吐" size="small"><div v-if="!interfaces.length" class="empty">暂无接口样本</div><div v-for="[name, item] in interfaces" :key="name" class="metric-row"><strong>{{ name }}</strong><span>↓ {{ bytes(item.receiveBytesPerSecond) }}</span><span>↑ {{ bytes(item.transmitBytesPerSecond) }}</span><span>丢包 {{ item.receiveDrops + item.transmitDrops }}</span></div></NCard>
    <NCard title="网络控制面" size="small"><div class="metric-row"><span>nft 包计数</span><strong>{{ latest?.nftPackets ?? 0 }}</strong></div><div class="metric-row"><span>CAKE backlog</span><strong>{{ latest?.cakeBacklogBytes ?? 0 }} B</strong></div><div class="metric-row"><span>CAKE drops</span><strong>{{ latest?.cakeDrops ?? 0 }}</strong></div><div class="metric-row"><span>ChangeSet</span><strong>{{ latest?.changeSetState || '空闲' }}</strong></div><div v-for="[name, latency] in wanLatency" :key="name" class="metric-row"><span>{{ name }} 延迟</span><strong>{{ latency.toFixed(1) }} ms</strong></div></NCard>
  </section>
</template>
