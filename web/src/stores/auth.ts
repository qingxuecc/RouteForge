import { ref } from 'vue'
import { defineStore } from 'pinia'

import { APIError, api } from '../api'

export type AuthPhase = 'loading' | 'setup' | 'login' | 'authenticated'

export const useAuthStore = defineStore('auth', () => {
  const phase = ref<AuthPhase>('loading')
  const actor = ref('')
  const setupAllowed = ref(false)
  let keepaliveTimer: number | undefined

  function stopKeepalive(): void {
    if (keepaliveTimer !== undefined) window.clearTimeout(keepaliveTimer)
    keepaliveTimer = undefined
  }

  function scheduleKeepalive(expiresAt: string): void {
    stopKeepalive()
    const remaining = Math.max(Date.parse(expiresAt) - Date.now(), 3_000)
    keepaliveTimer = window.setTimeout(refreshSession, Math.max(1_000, Math.floor(remaining / 3)))
  }

  function acceptSession(next: { actor: string; expiresAt: string }): void {
    actor.value = next.actor
    phase.value = 'authenticated'
    scheduleKeepalive(next.expiresAt)
  }

  async function initialize(): Promise<void> {
    phase.value = 'loading'
    const setup = await api.setupStatus()
    setupAllowed.value = setup.setupAllowed
    if (!setup.initialized) {
      phase.value = 'setup'
      return
    }
    try {
      acceptSession(await api.keepAlive())
    } catch (error) {
      if (!(error instanceof APIError) || error.status !== 401) throw error
      phase.value = 'login'
    }
  }

  async function login(username: string, password: string): Promise<void> {
    acceptSession(await api.createSession(username, password))
  }

  async function setup(username: string, password: string): Promise<void> {
    await api.setupAdmin(username, password)
    await login(username, password)
  }

  async function logout(): Promise<void> {
    try {
      await api.deleteSession()
    } catch {
      // An expired server session is already logged out from the UI's perspective.
    }
    markExpired()
  }

  async function refreshSession(): Promise<void> {
    try {
      acceptSession(await api.keepAlive())
    } catch {
      markExpired()
    }
  }

  function markExpired(): void {
    stopKeepalive()
    actor.value = ''
    phase.value = 'login'
  }

  window.addEventListener('routeforge:unauthorized', markExpired)

  return { phase, actor, setupAllowed, initialize, setup, login, logout, refreshSession, markExpired }
})
