import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

import { useThemeStore } from './theme'

describe('theme preference', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.removeAttribute('data-theme')
    vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: false })))
    setActivePinia(createPinia())
  })

  it('resolves the system theme once and persists explicit changes', () => {
    const theme = useThemeStore()
    expect(theme.mode).toBe('light')
    expect(document.documentElement.dataset.theme).toBe('light')

    theme.toggle()

    expect(theme.mode).toBe('dark')
    expect(localStorage.getItem('routeforge-theme')).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
  })
})
