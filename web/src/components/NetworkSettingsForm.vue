<script setup lang="ts">
import type { ChangeSet, InterfaceView, NetworkSettings, ValidationResult } from '../types'

const settings = defineModel<NetworkSettings>('settings', { required: true })

defineProps<{
  validation: ValidationResult | null
  frozenChangeSet: ChangeSet | null
  submitting: boolean
  lanPortCandidates: InterfaceView[]
}>()

defineEmits<{
  save: []
  preview: []
  freeze: []
}>()
</script>

<template>
  <section class="network-form">
    <div class="section-heading"><h2>LAN Bridge 与 DHCP 草稿</h2><span>草稿配置</span></div>
    <p>该表单保存期望配置。安全应用、60 秒确认和回滚由 ChangeSet 流程统一处理。</p>
    <form @submit.prevent="$emit('save')">
      <div class="field-grid">
        <label>Bridge 名称<input v-model.trim="settings.lan.bridgeName" required maxlength="15" /></label>
        <label>LAN IPv4 CIDR<input v-model.trim="settings.lan.cidr" required placeholder="10.10.1.1/24" /></label>
        <label>DHCP 起始地址<input v-model.trim="settings.dhcp.rangeStart" :disabled="!settings.dhcp.enabled" required /></label>
        <label>DHCP 结束地址<input v-model.trim="settings.dhcp.rangeEnd" :disabled="!settings.dhcp.enabled" required /></label>
        <label>租约时长<input v-model.trim="settings.dhcp.lease" :disabled="!settings.dhcp.enabled" required /></label>
        <label>本地域名<input v-model.trim="settings.dhcp.domain" :disabled="!settings.dhcp.enabled" required /></label>
      </div>
      <label class="checkbox"><input v-model="settings.dhcp.enabled" type="checkbox" />启用 dnsmasq DHCP/DNS</label>
      <label class="checkbox"><input v-model="settings.forwarding.enabled" type="checkbox" />启用 IPv4 转发</label>
      <fieldset v-if="lanPortCandidates.length">
        <legend>Bridge 端口</legend>
        <label v-for="item in lanPortCandidates" :key="item.managed!.id" class="checkbox">
          <input v-model="settings.lan.portInterfaceIds" type="checkbox" :value="item.managed!.id" />{{ item.managed!.displayName }}（{{ item.ifname }}）
        </label>
      </fieldset>
      <div class="actions"><button type="submit" :disabled="submitting">保存网络草稿</button><button type="button" class="secondary" @click="$emit('preview')">校验并预览计划</button></div>
    </form>
    <div v-if="validation" class="plan-result">
      <h3>{{ validation.valid ? '计划预览' : '校验问题' }}</h3>
      <p v-for="diagnostic in validation.diagnostics" :key="diagnostic.code + diagnostic.path" :class="diagnostic.severity">{{ diagnostic.path }}：{{ diagnostic.message }}</p>
      <ol v-if="validation.valid"><li v-for="step in validation.steps" :key="step.id"><strong>{{ step.kind }}</strong> · {{ step.summary }} <small>风险：{{ step.risk }}</small></li></ol>
      <div v-if="validation.valid" class="actions">
        <button type="button" :disabled="submitting || frozenChangeSet !== null" @click="$emit('freeze')">{{ frozenChangeSet ? '已冻结' : '冻结 ChangeSet' }}</button>
      </div>
      <p v-if="frozenChangeSet" class="notice">ChangeSet {{ frozenChangeSet.id }} · {{ frozenChangeSet.state }}。未执行任何系统变更。</p>
    </div>
  </section>
</template>
