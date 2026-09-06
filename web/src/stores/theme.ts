import { ref } from 'vue'
import { defineStore } from 'pinia'

export type ThemeMode = 'light' | 'dark'

const storageKey = 'routeforge-theme'

function initialTheme(): ThemeMode {
  const stored = localStorage.getItem(storageKey)
  if (stored === 'light' || stored === 'dark') return stored
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export const useThemeStore = defineStore('theme', () => {
  const mode = ref<ThemeMode>(initialTheme())

  function apply(next: ThemeMode, persist: boolean): void {
    mode.value = next
    document.documentElement.dataset.theme = next
    document.documentElement.style.colorScheme = next
    if (persist) localStorage.setItem(storageKey, next)
  }

  function toggle(): void {
    apply(mode.value === 'dark' ? 'light' : 'dark', true)
  }

  apply(mode.value, false)
  return { mode, toggle }
})
