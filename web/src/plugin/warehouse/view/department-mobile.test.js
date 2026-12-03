import { afterEach, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import Department from './department.vue'

const mocks = vi.hoisted(() => ({ route: null, push: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => mocks.route, useRouter: () => ({ currentRoute: { value: mocks.route }, push: mocks.push }) }))
vi.mock('@/pinia/modules/user', () => ({ useUserStore: () => ({ userInfo: { ID: 1 } }) }))
vi.mock('@/api/user', () => ({ getUserList: async () => ({ code: 0, data: { list: [] } }) }))
vi.mock('@/utils/format', () => ({ formatDate: value => String(value) }))
vi.mock('../api/common', () => ({
  idOf: item => item?.ID ?? item?.id,
  pageSequenceNumber: (index, page, size) => (page - 1) * size + index + 1,
  showError: vi.fn()
}))
vi.mock('../api/master', () => ({
  listMaster: async () => ({ list: [{ id: 17, name: '采购部', mnemonic: 'CGB' }], total: 1 }),
  detailMaster: vi.fn(), saveMaster: vi.fn(), deleteMaster: vi.fn()
}))

let wrapper
afterEach(() => { wrapper?.unmount(); sessionStorage.clear(); vi.clearAllMocks() })

it('opens the selected department from its mobile card without a double-click', async () => {
  mocks.route = reactive({ name: 'warehouseDepartment', path: '/warehouse/department', query: {}, params: {} })
  wrapper = mount(Department, { attachTo: document.body, global: { plugins: [ElementPlus] } })
  await flushPromises()
  const card = wrapper.get('.department-mobile-list .department-card')
  expect(card.text()).toContain('采购部')
  await card.findAll('button').find(button => button.text() === '编辑').trigger('click')
  expect(mocks.push).toHaveBeenCalledWith({ name: 'warehouseDepartment', query: { whDetail: 'departments', whId: '17' } })
})
