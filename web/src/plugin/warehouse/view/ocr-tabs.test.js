import { expect, it } from 'vitest'
import { fmtTitle } from '@/utils/fmtRouterTitle'
import { routeTabKey } from '@/utils/route-state'

it('gives the list and each photo a distinct tab identity and title', () => {
  const list = { name: 'ocrAnnotation', query: {} }
  const first = { ...list, query: { ocrPhoto: '25' } }
  const second = { ...list, query: { ocrPhoto: '26' } }
  expect(new Set([list, first, second].map(routeTabKey)).size).toBe(3)
  expect(fmtTitle('数据标注', list)).toBe('数据标注')
  expect(fmtTitle('数据标注', first)).toBe('数据标注 #25')
  expect(fmtTitle('数据标注', second)).toBe('数据标注 #26')
  expect(fmtTitle('送货单', { name: 'warehouseDelivery', query: { whDelivery: '1', ocrPhoto: '26' } })).toBe('送货单-编辑')
})
