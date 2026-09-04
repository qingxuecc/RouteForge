import { ref, type Ref } from 'vue'
import { api } from '../api'
import type { PortForward, PortForwardRequest } from '../types'

interface PortForwardManagerHandle {
  reset: () => void
}

export function usePortForwards(
  generation: Ref<number>,
  submitting: Ref<boolean>,
  message: Ref<string>,
  invalidatePlan: () => void,
) {
  const items = ref<PortForward[]>([])
  const manager = ref<PortForwardManagerHandle | null>(null)

  async function load(): Promise<void> {
    const response = await api.portForwards()
    items.value = response.items
  }

  async function save(id: string | null, request: PortForwardRequest): Promise<void> {
    submitting.value = true
    message.value = ''
    try {
      const response = id
        ? await api.updatePortForward(id, generation.value, request)
        : await api.createPortForward(generation.value, request)
      generation.value = response.generation
      const index = items.value.findIndex((item) => item.id === response.portForward.id)
      if (index >= 0) items.value.splice(index, 1, response.portForward)
      else items.value.push(response.portForward)
      invalidatePlan()
      manager.value?.reset()
      message.value = '端口转发草稿已保存，尚未修改 nftables。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '保存端口转发失败'
    } finally {
      submitting.value = false
    }
  }

  async function remove(item: PortForward): Promise<void> {
    if (!confirm(`删除端口转发“${item.name}”？该操作只修改草稿。`)) return
    submitting.value = true
    message.value = ''
    try {
      const response = await api.deletePortForward(item.id, generation.value)
      generation.value = response.generation
      items.value = items.value.filter((candidate) => candidate.id !== item.id)
      invalidatePlan()
      manager.value?.reset()
      message.value = '端口转发已从草稿删除，尚未修改 nftables。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '删除端口转发失败'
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
