<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ values: number[]; label: string; unit?: string }>()
const width = 240
const height = 64
const path = computed(() => {
  if (!props.values.length) return ''
  const minimum = Math.min(...props.values)
  const maximum = Math.max(...props.values)
  const span = maximum - minimum || 1
  return props.values.map((value, index) => {
    const x = props.values.length === 1 ? width : (index / (props.values.length - 1)) * width
    const y = height - ((value - minimum) / span) * (height - 6) - 3
    return `${index === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`
  }).join(' ')
})
const last = computed(() => props.values.at(-1) ?? 0)
</script>

<template>
  <div class="sparkline" role="img" :aria-label="`${label} 当前 ${last.toFixed(1)}${unit ?? ''}`">
    <svg :viewBox="`0 0 ${width} ${height}`" preserveAspectRatio="none" aria-hidden="true">
      <path v-if="path" :d="path" />
    </svg>
  </div>
</template>
