import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

import { api } from '../api'
import { useAuthStore } from './auth'

vi.mock('../api', () => ({
  api: {
    setupStatus: vi.fn(),
    setupAdmin: vi.fn(),
    createSession: vi.fn(),
    status: vi.fn(),
    keepAlive: vi.fn(),
    deleteSession: vi.fn(),
  },
}))

describe('administrator session', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
  })

  it('moves from first setup into an authenticated session', async () => {
    vi.mocked(api.setupStatus).mockResolvedValue({ initialized: false, setupAllowed: true })
    vi.mocked(api.setupAdmin).mockResolvedValue({ username: 'admin' })
    vi.mocked(api.createSession).mockResolvedValue({ actor: 'admin', expiresAt: new Date(Date.now() + 1_800_000).toISOString() })

    const auth = useAuthStore()
    await auth.initialize()
    expect(auth.phase).toBe('setup')

    await auth.setup('Admin', 'a secure password')

    expect(api.setupAdmin).toHaveBeenCalledWith('Admin', 'a secure password')
    expect(api.createSession).toHaveBeenCalledWith('Admin', 'a secure password')
    expect(auth.phase).toBe('authenticated')
    expect(auth.actor).toBe('admin')
  })
})
