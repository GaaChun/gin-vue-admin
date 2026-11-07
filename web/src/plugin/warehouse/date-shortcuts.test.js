import { afterEach, expect, it, vi } from 'vitest'
import { dateShortcuts, previousAndCurrentMonth, shortcutRange } from './date-shortcuts'

const labels = dates => dates.map(date => [date.getFullYear(), date.getMonth() + 1, date.getDate()])

afterEach(() => vi.useRealTimers())

it('offers the reconciliation presets and preserves Shanghai calendar boundaries', () => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-01-01T00:00:00+08:00'))
  expect(dateShortcuts.map(item => item.text)).toEqual(['今天', '昨天', '今年', '去年', '上周', '本周', '本月', '上月', '前月'])
  expect(labels(shortcutRange('yesterday'))).toEqual([[2025, 12, 31], [2025, 12, 31]])
  expect(labels(shortcutRange('lastMonth'))).toEqual([[2025, 12, 1], [2025, 12, 31]])
})

it('opens the range on the previous and current month', () => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date(2026, 0, 15))
  expect(labels(previousAndCurrentMonth())).toEqual([[2025, 12, 1], [2026, 1, 1]])
})
