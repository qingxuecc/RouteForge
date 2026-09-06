<script setup lang="ts">
import { storeToRefs } from 'pinia'
import DockerOverview from '../components/DockerOverview.vue'
import { useNetworkStore } from '../stores/network'
const { dockerInventory } = storeToRefs(useNetworkStore())
</script>

<template><DockerOverview :inventory="dockerInventory" /></template>
