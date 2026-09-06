import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { describe, expect, it } from 'vitest'

import IPv6Page from './IPv6Page.vue'

describe('IPv6Page', () => {
  it('initializes a form from the reactive network store', () => {
    const pinia = createPinia()
    setActivePinia(pinia)

    const wrapper = mount(IPv6Page, { global: { plugins: [pinia] } })

    expect(wrapper.get('select').element.value).toBe('disabled')
  })
})
