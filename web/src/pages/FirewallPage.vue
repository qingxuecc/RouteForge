<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { ref } from 'vue'
import PortForwardManager from '../components/PortForwardManager.vue'
import TrafficRuleManager from '../components/TrafficRuleManager.vue'
import ZoneOverview from '../components/ZoneOverview.vue'
import { useNetworkStore } from '../stores/network'

const network = useNetworkStore()
const { zoneOverview, portForwards, trafficRules, interfaces, submitting, portForwardManager, trafficRuleManager } = storeToRefs(network)
const activeTab = ref<'rules' | 'forwards' | 'zones'>('rules')
</script>

<template>
  <div class="firewall-tablist" role="tablist" aria-label="防火墙设置">
    <button id="firewall-tab-rules" type="button" role="tab" :aria-selected="activeTab === 'rules'" aria-controls="firewall-panel-rules" :class="{ active: activeTab === 'rules' }" @click="activeTab = 'rules'">
      通信规则
    </button>
    <button id="firewall-tab-forwards" type="button" role="tab" :aria-selected="activeTab === 'forwards'" aria-controls="firewall-panel-forwards" :class="{ active: activeTab === 'forwards' }" @click="activeTab = 'forwards'">
      端口转发
    </button>
    <button id="firewall-tab-zones" type="button" role="tab" :aria-selected="activeTab === 'zones'" aria-controls="firewall-panel-zones" :class="{ active: activeTab === 'zones' }" @click="activeTab = 'zones'">
      区域概览
    </button>
  </div>
  <div id="firewall-panel-rules" v-show="activeTab === 'rules'" role="tabpanel" aria-labelledby="firewall-tab-rules">
    <TrafficRuleManager ref="trafficRuleManager" :items="trafficRules" :submitting="submitting" @save="network.saveTrafficRule" @remove="network.removeTrafficRule" />
  </div>
  <div id="firewall-panel-forwards" v-show="activeTab === 'forwards'" role="tabpanel" aria-labelledby="firewall-tab-forwards">
    <PortForwardManager ref="portForwardManager" :items="portForwards" :interfaces="interfaces" :submitting="submitting" @save="network.savePortForward" @remove="network.removePortForward" />
  </div>
  <div id="firewall-panel-zones" v-show="activeTab === 'zones'" role="tabpanel" aria-labelledby="firewall-tab-zones">
    <ZoneOverview :overview="zoneOverview" />
  </div>
</template>
