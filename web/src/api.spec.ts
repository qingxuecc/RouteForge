import { afterEach, describe, expect, it, vi } from 'vitest'

import { APIError, request } from './api'
import type { ChangeSet } from './types'

describe('API errors', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('preserves structured ChangeSet failure details', async () => {
    const failed: ChangeSet = {
      id: 'change-1', baseGeneration: 1, state: 'failed', plan: { valid: true, diagnostics: [], steps: [] }, config: {},
      warningsAcknowledged: true, createdAt: '2026-09-06T12:00:00Z', failure: 'snapshot failed',
    }
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      code: 'changeset_execution_failed',
      message: 'operation failed',
      changeSet: failed,
    }), { status: 422, headers: { 'Content-Type': 'application/json' } })))

    const error = await request('/api/v1/changesets/change-1/apply', { method: 'POST' }).catch((cause) => cause)

    expect(error).toBeInstanceOf(APIError)
    expect((error as APIError).body?.changeSet?.failure).toBe('snapshot failed')
  })
})
