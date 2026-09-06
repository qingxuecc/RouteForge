import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import TrafficRuleManager from './TrafficRuleManager.vue'

describe('TrafficRuleManager', () => {
  it('submits a typed traffic rule draft', async () => {
    const wrapper = mount(TrafficRuleManager, { props: { items: [], submitting: false } })
    await wrapper.get('input[placeholder="允许访客使用 DNS"]').setValue('允许管理端口')
    const numberInputs = wrapper.findAll('input[type="number"]')
    await numberInputs[2].setValue('8443')
    await wrapper.get('form').trigger('submit')

    const emitted = wrapper.emitted('save')
    expect(emitted).toHaveLength(1)
    expect(emitted?.[0]).toEqual([null, expect.objectContaining({
      name: '允许管理端口', sourceZone: 'lan', destinationZone: 'device', protocol: 'tcp', destinationPort: 8443, action: 'accept',
    })])
  })
})
