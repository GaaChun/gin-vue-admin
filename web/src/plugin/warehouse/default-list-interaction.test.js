import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import Customer from '@/view/example/customer/customer.vue'

const mocks = vi.hoisted(() => ({ getCustomer: vi.fn() }))
vi.mock('@/api/customer', () => ({
  createExaCustomer: vi.fn(),
  updateExaCustomer: vi.fn(),
  deleteExaCustomer: vi.fn(),
  getExaCustomer: mocks.getCustomer,
  getExaCustomerList: async () => ({ code: 0, data: { list: [
    { ID: 1, customerName: 'First', customerPhoneData: '100', sysUserId: 1 },
    { ID: 2, customerName: 'Second', customerPhoneData: '200', sysUserId: 2 }
  ], total: 2, page: 1, pageSize: 10 } })
}))

let wrapper
afterEach(() => { wrapper?.unmount(); vi.clearAllMocks() })

it('toggles only the clicked list row independently of checkboxes and row actions', async () => {
  mocks.getCustomer.mockResolvedValue({ code: 0, data: { customer: { ID: 1, customerName: 'First' } } })
  wrapper = mount(Customer, { attachTo: document.body, global: { plugins: [ElementPlus] } })
  await flushPromises()
  const rows = wrapper.findAll('.el-table__body-wrapper tbody tr')
  await rows[0].findAll('td')[2].trigger('click')
  expect(rows[0].classes()).toContain('current-row')
  await rows[1].findAll('td')[2].trigger('click')
  expect(rows[0].classes()).not.toContain('current-row')
  expect(rows[1].classes()).toContain('current-row')
  await rows[1].findAll('td')[2].trigger('click')
  expect(rows[1].classes()).not.toContain('current-row')
  await rows[0].find('input[type="checkbox"]').setValue(true)
  expect(rows[0].classes()).not.toContain('current-row')
  expect(rows[0].find('input[type="checkbox"]').element.checked).toBe(true)
  await rows[0].find('button').trigger('click')
  await flushPromises()
  expect(mocks.getCustomer).toHaveBeenCalledWith({ ID: 1 })
  expect(rows[0].classes()).not.toContain('current-row')
})
