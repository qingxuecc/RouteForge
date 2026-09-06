import { ref, type Ref } from 'vue'

import { api } from '../api'
import type { TrafficRule, TrafficRuleRequest } from '../types'

interface TrafficRuleManagerHandle {
  reset: () => void
}

export function useTrafficRules(
  generation: Ref<number>,
  submitting: Ref<boolean>,
  message: Ref<string>,
  invalidatePlan: () => void,
) {
  const items = ref<TrafficRule[]>([])
  const manager = ref<TrafficRuleManagerHandle | null>(null)

  async function load(): Promise<void> {
    const response = await api.trafficRules()
    items.value = response.items ?? []
  }

  async function save(id: string | null, request: TrafficRuleRequest): Promise<void> {
    submitting.value = true
    message.value = ''
    try {
      const response = id
        ? await api.updateTrafficRule(id, generation.value, request)
        : await api.createTrafficRule(generation.value, request)
      generation.value = response.generation
      const index = items.value.findIndex((item) => item.id === response.trafficRule.id)
      if (index >= 0) items.value.splice(index, 1, response.trafficRule)
      else items.value.push(response.trafficRule)
      items.value.sort((left, right) => left.priority - right.priority || left.name.localeCompare(right.name))
      invalidatePlan()
      manager.value?.reset()
      message.value = '通信规则草稿已保存，尚未修改 nftables。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '保存通信规则失败'
    } finally {
      submitting.value = false
    }
  }

  async function remove(item: TrafficRule): Promise<void> {
    if (!confirm(`删除通信规则“${item.name}”？该操作只修改草稿。`)) return
    submitting.value = true
    message.value = ''
    try {
      const response = await api.deleteTrafficRule(item.id, generation.value)
      generation.value = response.generation
      items.value = items.value.filter((candidate) => candidate.id !== item.id)
      invalidatePlan()
      manager.value?.reset()
      message.value = '通信规则已从草稿删除，尚未修改 nftables。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '删除通信规则失败'
    } finally {
      submitting.value = false
    }
  }

  function clear(): void {
    items.value = []
    manager.value?.reset()
  }

  return { items, manager, load, save, remove, clear }
}
