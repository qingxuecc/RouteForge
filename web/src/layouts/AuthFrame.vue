<script setup lang="ts">
defineProps<{ eyebrow: string; title: string; description: string }>()
</script>

<template>
  <main class="auth-page">
    <section class="auth-brand" aria-label="RouteForge">
      <div class="brand-mark" aria-hidden="true">RF</div>
      <p class="eyebrow">{{ eyebrow }}</p>
      <h1>{{ title }}</h1>
      <p>{{ description }}</p>
      <div class="trust-note">本地控制平面 · 安全事务 · 自动回滚</div>
    </section>
    <section class="auth-panel"><slot /></section>
  </main>
</template>
