import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import MetricSparkline from './MetricSparkline.vue'

describe('MetricSparkline', () => {
  it('renders a bounded path and an accessible current value', () => {
    const wrapper = mount(MetricSparkline, { props: { label: 'CPU 使用率', unit: '%', values: [10, 40, 20] } })

    expect(wrapper.attributes('aria-label')).toBe('CPU 使用率 当前 20.0%')
    expect(wrapper.get('path').attributes('d')).toMatch(/^M0\.0,/)
    expect(wrapper.get('path').attributes('d')).toContain('L240.0,')
  })

  it('does not draw a misleading path without samples', () => {
    const wrapper = mount(MetricSparkline, { props: { label: '负载', values: [] } })
    expect(wrapper.find('path').exists()).toBe(false)
  })
})
