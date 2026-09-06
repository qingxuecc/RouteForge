<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { NAlert, NButton, NCard, NTag } from 'naive-ui'

import { api } from '../api'
import type { AuditEvent } from '../types'

const items = ref<AuditEvent[]>([])
const error = ref('')
const loading = ref(false)
async function load(): Promise<void> {
  loading.value = true
  try { items.value = (await api.auditEvents(100)).items; error.value = '' }
  catch (cause) { error.value = cause instanceof Error ? cause.message : '无法加载审计日志' }
  finally { loading.value = false }
}
onMounted(load)
</script>

<template>
  <section><div class="section-heading"><div><h2>审计日志</h2><p>最近 100 条认证、配置、ChangeSet 和运行时状态事件。</p></div><NButton :loading="loading" @click="load">刷新</NButton></div><NAlert v-if="error" type="error" :title="error" /><div class="audit-list"><NCard v-for="item in items" :key="item.id" size="small"><div class="audit-row"><time :datetime="item.createdAt">{{ new Date(item.createdAt).toLocaleString() }}</time><strong>{{ item.action }}</strong><span>{{ item.actor }} · {{ item.source }}</span><span>{{ item.objectType }}/{{ item.objectId }}</span><NTag :type="item.result === 'success' ? 'success' : 'error'">{{ item.result }}</NTag></div></NCard></div><div v-if="!loading && !items.length" class="empty">暂无审计事件。</div></section>
</template>
