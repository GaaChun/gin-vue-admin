import { expect, it } from 'vitest'
import { useToggleTableRow } from '@/utils/use-toggle-table-row'

it('toggles one highlighted row without affecting other table instances', () => {
  const list = useToggleTableRow()
  const otherList = useToggleTableRow()
  const first = { id: 1 }
  const second = { id: 2 }
  const click = { target: document.createElement('span') }

  list.toggleRow(first, {}, click)
  expect(list.rowClassName({ row: first })).toBe('current-row')
  expect(otherList.rowClassName({ row: first })).toBe('')
  list.toggleRow(second, {}, click)
  expect(list.rowClassName({ row: first })).toBe('')
  expect(list.rowClassName({ row: second })).toBe('current-row')
  list.toggleRow(second, {}, click)
  expect(list.rowClassName({ row: second })).toBe('')
})

it('ignores clicks inside controls and tree expanders', () => {
  const list = useToggleTableRow()
  const row = { id: 1 }
  const controls = ['button', 'a', 'input', 'label', '[role="button"]', '.el-table__expand-icon', '.el-cascader', '.el-popover__reference']
  for (const selector of controls) {
    const control = document.createElement(selector.startsWith('.') || selector.startsWith('[') ? 'span' : selector)
    if (selector.startsWith('.')) control.className = selector.slice(1)
    if (selector.startsWith('[')) control.setAttribute('role', 'button')
    const child = document.createElement('span')
    control.appendChild(child)
    list.toggleRow(row, {}, { target: child })
    expect(list.rowClassName({ row })).toBe('')
  }
})
