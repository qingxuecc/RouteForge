<script setup lang="ts">
import type { DockerInventory, DockerPublishedPort } from '../types'

defineProps<{ inventory: DockerInventory | null }>()

function exposureLabel(port: DockerPublishedPort): string {
  if (port.exposure === 'all_interfaces') return '全部主机接口'
  if (port.exposure === 'loopback') return '仅本机'
  return port.hostIp || '指定地址'
}

function shortID(id: string): string {
  return id.slice(0, 12)
}
</script>

<template>
  <section>
    <div class="section-heading">
      <h2>Docker 只读发现</h2>
      <span>{{ inventory?.available ? `Engine ${inventory.engine.version}` : '不可用' }}</span>
    </div>
    <p v-if="!inventory" class="empty">正在读取 Docker Engine 状态…</p>
    <p v-else-if="!inventory.available" class="empty">{{ inventory.diagnostic }}。RouteForge 不会因此修改或启动 Docker。</p>
    <template v-else>
      <div class="docker-summary">
        <div><strong>{{ inventory.networks.length }}</strong><small>网络</small></div>
        <div><strong>{{ inventory.containers.length }}</strong><small>容器</small></div>
        <div><strong>{{ inventory.publishedPorts.length }}</strong><small>已发布端口</small></div>
      </div>

      <h3 class="subheading">Docker 网络</h3>
      <article v-for="network in inventory.networks" :key="network.id" class="docker-row">
        <div><strong>{{ network.name }}</strong><p>{{ network.driver }}<span v-if="network.interfaceName"> · {{ network.interfaceName }}</span> · {{ network.scope }} · {{ network.ipv4Subnets.join(', ') || '无 IPv4 子网' }}</p></div>
        <span>{{ network.internal ? '内部网络' : '可路由网络' }}</span>
      </article>
      <p v-if="inventory.networks.length === 0" class="empty">未发现 Docker 网络。</p>

      <h3 class="subheading">已发布端口</h3>
      <p v-if="inventory.publishedPorts.length === 0" class="empty">未发现对主机发布的容器端口。</p>
      <article v-for="port in inventory.publishedPorts" :key="`${port.containerId}-${port.hostIp}-${port.hostPort}-${port.protocol}`" class="docker-row">
        <div><strong>{{ port.containerName }}</strong><p>{{ port.hostIp || '0.0.0.0' }}:{{ port.hostPort }} → {{ port.containerPort }}/{{ port.protocol }}</p></div>
        <span :class="{ warning: port.exposure === 'all_interfaces' }">{{ exposureLabel(port) }}</span>
      </article>

      <h3 class="subheading">容器与网络</h3>
      <article v-for="container in inventory.containers" :key="container.id" class="docker-row">
        <div><strong>{{ container.names[0] || shortID(container.id) }}</strong><p>{{ container.image }} · {{ container.status }}</p></div>
        <div class="chips"><span v-for="network in container.networks" :key="network.networkId">{{ network.name }} {{ network.ipv4Address }}</span></div>
      </article>
      <p v-if="inventory.containers.length === 0" class="empty">未发现容器。</p>
    </template>
  </section>
</template>
