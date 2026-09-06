import { request } from '../../api'
import type { MetricHistory } from './types'

export function metricHistory(resolution: 'raw' | 'minute' = 'raw'): Promise<MetricHistory> {
  return request<MetricHistory>(`/api/v1/metrics/history?resolution=${resolution}`)
}
