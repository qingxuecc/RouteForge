<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import { NButton, NLayout, NLayoutContent, NLayoutHeader, NLayoutSider, NMenu, NTag, type MenuOption } from 'naive-ui'
import { RouterView, useRoute, useRouter } from 'vue-router'

import { useUplinkStore } from '../features/uplinks/store'
import { useAuthStore } from '../stores/auth'
import { useNetworkStore } from '../stores/network'
import { useThemeStore } from '../stores/theme'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const network = useNetworkStore()
const uplinks = useUplinkStore()
const theme = useThemeStore()
const title = computed(() => String(route.meta.title ?? 'RouteForge'))
const refreshing = computed(() => network.loading || uplinks.loading)

function item(label: string, key: string): MenuOption { return { label, key } }
function group(label: string, children: MenuOption[]): MenuOption { return { type: 'group', label, key: label, children } }

const menu: MenuOption[] = [
  group('概览', [item('运行状态', '/dashboard'), item('性能监控', '/performance')]),
  group('网络', [item('接口管理', '/interfaces'), item('LAN / VLAN / Guest', '/network/lan'), item('IPv6 PD / RA', '/network/ipv6'), item('WAN / PPPoE', '/network/wan'), item('Multi-WAN / 策略路由', '/network/multi-wan'), item('QoS / CAKE', '/network/qos')]),
  group('安全与 VPN', [item('防火墙与端口转发', '/firewall'), item('WireGuard', '/wireguard')]),
  group('服务', [item('DHCP / DNS', '/services/dhcp-dns'), item('Docker', '/services/docker')]),
  group('系统', [item('ChangeSet', '/system/changesets'), item('审计日志', '/system/audit'), item('管理员设置', '/system/account')]),
]

async function logout(): Promise<void> {
  await auth.logout()
  network.clear()
  await router.replace('/login')
}

async function refresh(): Promise<void> {
  await Promise.all([
    network.load(),
    uplinks.loaded ? uplinks.load(true) : Promise.resolve(),
  ])
}

onMounted(() => { if (!network.status) void network.load() })
watch(() => auth.phase, (phase) => { if (phase === 'login') void router.replace('/login') })
</script>

<template>
  <NLayout class="app-layout" has-sider>
    <NLayoutSider bordered collapse-mode="width" :collapsed-width="64" :width="248" show-trigger="bar" content-style="padding: 16px 10px;">
      <div class="sidebar-brand"><span class="brand-mark small" aria-hidden="true">RF</span><div><strong>RouteForge</strong><small>Network Control</small></div></div>
      <NMenu :value="route.path" :options="menu" :collapsed-width="44" :collapsed-icon-size="18" @update:value="(key) => router.push(String(key))" />
    </NLayoutSider>
    <NLayout>
      <NLayoutHeader bordered class="topbar">
        <div><p class="eyebrow">安全网络变更控制面</p><h1>{{ title }}</h1></div>
        <div class="topbar-actions">
          <NTag :type="network.status?.status === 'healthy' ? 'success' : 'warning'" round>{{ network.status?.status ?? 'unknown' }}</NTag>
          <NButton quaternary @click="theme.toggle">{{ theme.mode === 'dark' ? '浅色主题' : '深色主题' }}</NButton>
          <NButton quaternary :loading="refreshing" @click="refresh">刷新</NButton>
          <NButton secondary @click="logout">退出 {{ auth.actor }}</NButton>
        </div>
      </NLayoutHeader>
      <NLayoutContent class="content-shell">
        <p v-if="network.message" class="notice" role="status">{{ network.message }}</p>
        <RouterView />
      </NLayoutContent>
    </NLayout>
  </NLayout>
</template>
