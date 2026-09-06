<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import InterfaceSections from '../components/InterfaceSections.vue'
import ManageInterfaceDialog from '../components/ManageInterfaceDialog.vue'
import { useNetworkStore } from '../stores/network'
import type { InterfaceView, ManageRequest } from '../types'

const network = useNetworkStore()
const { managed, available, needsAttention, submitting } = storeToRefs(network)
const selected = ref<InterfaceView | null>(null)
const staticDNS = ref('')
const form = reactive<ManageRequest>({ displayName: '', purpose: 'wan', ipv4: { method: 'dhcp' }, defaultRoute: true, mtu: 1500 })

watch(() => form.purpose, (purpose) => {
  if (purpose === 'lan_bridge_port' || purpose === 'segment_port') { form.ipv4 = { method: 'none' }; form.defaultRoute = false }
  else if (purpose === 'wan' && form.ipv4.method === 'none') { form.ipv4 = { method: 'dhcp' }; form.defaultRoute = true }
})

function openManage(item: InterfaceView): void {
  selected.value = item
  Object.assign(form, { displayName: item.ifname || item.mac, purpose: 'wan', ipv4: { method: 'dhcp' }, defaultRoute: true, mtu: item.mtu || 1500 })
  staticDNS.value = ''
}

async function manage(): Promise<void> {
  if (!selected.value) return
  const request: ManageRequest = { ...form, ipv4: { ...form.ipv4, dns: staticDNS.value.split(',').map((value) => value.trim()).filter(Boolean) } }
  await network.manage(selected.value.observedId, request)
  selected.value = null
}
</script>

<template>
  <InterfaceSections :managed="managed" :available="available" :needs-attention="needsAttention" @manage="openManage" @unmanage="network.unmanage" />
  <ManageInterfaceDialog v-model:selected="selected" :form="form" v-model:static-d-n-s="staticDNS" :submitting="submitting" @submit="manage" />
</template>
