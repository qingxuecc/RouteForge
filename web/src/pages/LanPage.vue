<script setup lang="ts">
import { storeToRefs } from 'pinia'
import NetworkSegmentManager from '../components/NetworkSegmentManager.vue'
import BridgeManager from '../components/BridgeManager.vue'
import { useNetworkStore } from '../stores/network'

const network = useNetworkStore()
const { validation, frozenChangeSet, submitting } = storeToRefs(network)
</script>

<template>
  <BridgeManager />
  <NetworkSegmentManager />
  <section class="plan-panel">
    <div class="section-heading"><div><h2>安全应用计划</h2><p>先校验所有网段、接口、防火墙与 DHCP，再冻结 ChangeSet。</p></div><div class="actions"><button class="secondary" @click="network.previewPlan">校验并预览</button><button :disabled="submitting || !validation?.valid" @click="network.freezeChangeSet">冻结 ChangeSet</button></div></div>
    <p v-if="!validation" class="empty">尚未生成计划。</p>
    <div v-else>
      <p v-for="diagnostic in validation.diagnostics" :key="`${diagnostic.path}:${diagnostic.code}`" :class="diagnostic.severity === 'error' ? 'error' : 'warning'">{{ diagnostic.path }}：{{ diagnostic.message }}</p>
      <ol><li v-for="step in validation.steps" :key="step.id"><strong>{{ step.summary }}</strong> <small>{{ step.kind }} · {{ step.risk }}</small></li></ol>
    </div>
    <p v-if="frozenChangeSet" class="notice">ChangeSet {{ frozenChangeSet.id }} 已冻结，状态：{{ frozenChangeSet.state }}</p>
  </section>
</template>
