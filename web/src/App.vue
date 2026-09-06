<script setup lang="ts">
import { computed } from 'vue'
import { darkTheme, NConfigProvider, NGlobalStyle, NMessageProvider, type GlobalThemeOverrides } from 'naive-ui'
import { RouterView } from 'vue-router'

import { useThemeStore } from './stores/theme'

const theme = useThemeStore()
const activeTheme = computed(() => theme.mode === 'dark' ? darkTheme : null)
const themeOverrides: GlobalThemeOverrides = {
  common: {
    primaryColor: '#22c55e',
    primaryColorHover: '#16a34a',
    primaryColorPressed: '#15803d',
    borderRadius: '8px',
    fontFamily: '"Fira Sans", Inter, ui-sans-serif, system-ui, sans-serif',
    fontFamilyMono: '"Fira Code", ui-monospace, monospace',
  },
}
</script>

<template>
  <NConfigProvider :theme="activeTheme" :theme-overrides="themeOverrides">
    <NGlobalStyle />
    <NMessageProvider><RouterView /></NMessageProvider>
  </NConfigProvider>
</template>
