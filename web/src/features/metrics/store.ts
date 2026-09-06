import { computed, ref } from 'vue'
import { defineStore } from 'pinia'

import { metricHistory } from './client'
import type { MetricSample } from './types'

const clientLimit = 180

export const useMetricStore = defineStore('metrics', () => {
  const samples = ref<MetricSample[]>([])
  const connected = ref(false)
  const error = ref('')
  let stream: EventSource | undefined

  const latest = computed(() => samples.value.at(-1))

  async function load(): Promise<void> {
    try {
      samples.value = (await metricHistory()).samples.slice(-clientLimit)
      error.value = ''
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : '无法加载性能历史'
    }
  }

  function start(): void {
    stop()
    stream = new EventSource('/api/v1/metrics/stream')
    stream.addEventListener('open', () => { connected.value = true; error.value = '' })
    stream.addEventListener('sample', (event) => {
      const sample = JSON.parse((event as MessageEvent<string>).data) as MetricSample
      samples.value = [...samples.value, sample].slice(-clientLimit)
    })
    stream.addEventListener('error', () => { connected.value = false; error.value = '实时指标连接已中断，浏览器将自动重试' })
  }

  function stop(): void {
    stream?.close()
    stream = undefined
    connected.value = false
  }

  return { samples, latest, connected, error, load, start, stop }
})
