<script setup lang="ts">
import type { ZoneAction, ZoneOverview } from '../types'

defineProps<{ overview: ZoneOverview | null }>()

function actionLabel(action: ZoneAction): string {
  return action === 'accept' ? '允许' : '拒绝'
}

function inputPolicyLabel(policy: string): string {
  if (policy === 'accept') return '允许'
  if (policy === 'restricted') return '受限'
  if (policy === 'drop') return '拒绝'
  return '沿用主机策略'
}
</script>

<template>
  <section>
    <div class="section-heading">
      <h2>Zone 默认策略</h2>
      <span>LAN / Docker / WAN</span>
    </div>
    <p v-if="!overview" class="empty">正在解析有效 Zone 策略…</p>
    <template v-else>
      <div class="zone-grid">
        <article v-for="zone in overview.zones" :key="zone.id" class="zone-card">
          <div><strong>{{ zone.name }}</strong><small>输入策略：{{ inputPolicyLabel(zone.inputPolicy) }}</small></div>
          <p v-if="zone.members.length === 0">当前无成员</p>
          <p v-for="member in zone.members" :key="`${member.kind}-${member.resourceId}`">
            {{ member.name }}<span v-if="member.interfaceName"> · {{ member.interfaceName }}</span>
            <span v-if="member.cidrs.length"> · {{ member.cidrs.join(', ') }}</span>
          </p>
        </article>
      </div>

      <div class="policy-matrix" aria-label="Zone 转发策略">
        <div v-for="policy in overview.forwardPolicies" :key="`${policy.source}-${policy.destination}`">
          <span>{{ policy.source }} → {{ policy.destination }}</span>
          <strong :class="policy.action">{{ actionLabel(policy.action) }}</strong>
        </div>
      </div>

      <p class="ownership-note">
        RouteForge 仅拥有 {{ overview.ownership.ownedTables.join('、') }}；Docker 为 {{ overview.ownership.dockerMode }}，不会修改其网络、规则表或已发布端口。
      </p>
      <p class="ownership-note">应用策略后，WAN 入站及外部到 LAN 的默认拒绝绑定稳定接口边界，新建或重建 Docker bridge 无需等待刷新即可受保护。显式转发目标变更仍须通过 ChangeSet 应用。</p>
      <p v-if="!overview.dockerAvailable" class="warning">{{ overview.dockerDiagnostic || 'Docker 当前不可用' }}，Docker Zone 暂无有效成员。</p>
    </template>
  </section>
</template>
