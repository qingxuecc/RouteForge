<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { NAlert, NButton, NCard, NTag } from 'naive-ui'

import { useNetworkStore } from '../stores/network'

const network = useNetworkStore()
const { validation, frozenChangeSet, status, submitting } = storeToRefs(network)
const now = ref(Date.now())
let timer: number | undefined
const current = computed(() => frozenChangeSet.value ?? status.value?.activeChangeSet ?? null)
const remaining = computed(() => current.value?.confirmationDeadline ? Math.max(0, Math.ceil((Date.parse(current.value.confirmationDeadline) - now.value) / 1000)) : null)
const riskType = (risk: string): 'default' | 'warning' | 'error' => risk === 'high' ? 'error' : risk === 'medium' ? 'warning' : 'default'

onMounted(() => { timer = window.setInterval(() => { now.value = Date.now() }, 1000) })
onBeforeUnmount(() => { if (timer !== undefined) window.clearInterval(timer) })
</script>

<template>
  <section><div class="section-heading"><div><h2>ChangeSet</h2><p>所有网络草稿都必须经过校验、冻结、应用、健康检查和人工确认。</p></div><NButton :loading="submitting" @click="network.previewPlan">重新校验</NButton></div>
    <NAlert v-if="status?.activeChangeSet && !frozenChangeSet" type="warning" title="检测到等待确认的主机变更" />
    <NCard v-if="current" class="changeset-card"><template #header><div class="card-title"><strong>{{ current.id }}</strong><NTag :type="current.state === 'confirmed' ? 'success' : current.state === 'failed' ? 'error' : 'warning'">{{ current.state }}</NTag></div></template><dl><div><dt>基础配置版本</dt><dd>{{ current.baseGeneration }}</dd></div><div><dt>创建时间</dt><dd>{{ new Date(current.createdAt).toLocaleString() }}</dd></div><div v-if="remaining !== null"><dt>确认剩余</dt><dd>{{ remaining }} 秒</dd></div></dl><NAlert v-if="current.failure" type="error" :title="current.failure" /><div class="actions"><NButton v-if="current.state === 'validated'" type="primary" :loading="submitting" @click="network.executeChangeSet('apply', current)">应用变更</NButton><template v-if="current.state === 'pending_confirmation'"><NButton type="primary" :loading="submitting" @click="network.executeChangeSet('confirm', current)">确认网络正常</NButton><NButton type="error" ghost :loading="submitting" @click="network.executeChangeSet('rollback', current)">立即回滚</NButton></template></div></NCard>
    <NCard v-else-if="validation" title="计划预览"><NAlert v-if="!validation.valid" type="error" title="草稿校验未通过" /><p v-for="diagnostic in validation.diagnostics" :key="diagnostic.code + diagnostic.path">{{ diagnostic.path }}：{{ diagnostic.message }}</p><ol class="plan-list"><li v-for="step in validation.steps" :key="step.id"><div><strong>{{ step.summary }}</strong><small>{{ step.kind }} · 可回滚：{{ step.reversible ? '是' : '否' }}</small></div><NTag :type="riskType(step.risk)">{{ step.risk }}</NTag></li></ol><div class="actions"><NButton v-if="validation.valid" type="primary" :loading="submitting" @click="network.freezeChangeSet">冻结 ChangeSet</NButton></div></NCard>
    <div v-else class="empty">尚未生成计划。先保存各模块草稿，再点击“重新校验”。</div>
  </section>
</template>
