import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import Master from './master.vue'

const mocks = vi.hoisted(() => ({ route: null, push: vi.fn(), list: vi.fn() }))
vi.mock('vue-router', () => ({ useRoute: () => mocks.route, useRouter: () => ({ push: mocks.push, replace: vi.fn() }) }))
vi.mock('@/api/user', () => ({ getUserList: async () => ({ code: 0, data: { list: [] } }) }))
vi.mock('@/pinia/modules/user', () => ({ useUserStore: () => ({ userInfo: { ID: 1 } }) }))
vi.mock('@/utils/format', () => ({ formatDate: value => String(value) }))
vi.mock('../api/table-widths', () => ({ getTableWidths: async () => ({}), saveTableWidths: vi.fn() }))
vi.mock('../api/common', () => ({
  allOptions: async () => [], idOf: item => item?.ID ?? item?.id,
  pageSequenceNumber: (index, page, size) => (page - 1) * size + index + 1, showError: vi.fn()
}))
vi.mock('../api/master', () => ({
  listMaster: mocks.list,
  getCategoryTree: async () => [{ id: 1, name: '原料', code: 'A', mnemonic: 'YL', children: [{ id: 2, name: '钢材', code: 'B', mnemonic: 'GC', children: [{ id: 3, name: '钢板', code: 'C', mnemonic: 'GB' }] }] }],
  detailMaster: vi.fn(), deleteMaster: vi.fn(), downloadMasterTemplate: vi.fn(), exportMaster: vi.fn(),
  importMaster: vi.fn(), reserveMasterCode: vi.fn(), saveMaster: vi.fn(), suggestMasterMnemonic: vi.fn(), uploadMasterImage: vi.fn()
}))

let wrapper
beforeEach(() => {
  mocks.route = reactive({ name: 'warehouseCategory', query: {} })
  mocks.list.mockResolvedValue({ list: [{ id: 7, name: '千克' }], total: 21 })
})
afterEach(() => { wrapper?.unmount(); wrapper = undefined; vi.clearAllMocks() })
async function render() {
  wrapper = mount(Master, { attachTo: document.body, global: { plugins: [ElementPlus] } })
  await flushPromises()
}

it('shows category descendants with their paths and explicit operations', async () => {
  await render()
  const cards = wrapper.findAll('.master-mobile-list .master-card')
  expect(cards).toHaveLength(3)
  expect(cards[2].text()).toContain('原料 / 钢材')
  await cards[2].findAll('button').find(button => button.text() === '编辑').trigger('click')
  expect(mocks.push).toHaveBeenCalledWith({ name: 'warehouseCategory', query: { whDetail: 'categories', whId: '3' } })
  await cards[2].findAll('button').find(button => button.text() === '新增下级').trigger('click')
  expect(mocks.push).toHaveBeenCalledWith({ name: 'warehouseCategory', query: { whDetail: 'categories', whNew: '1', whParent: '3' } })
})

it('uses existing search and pagination for mobile unit cards', async () => {
  mocks.route.name = 'warehouseUnit'
  await render()
  expect(wrapper.get('.master-mobile-list').text()).toContain('千克')
  await wrapper.get('.master-mobile-pagination button:last-child').trigger('click')
  await flushPromises()
  expect(mocks.list).toHaveBeenLastCalledWith('units', expect.objectContaining({ page: 2, pageSize: 20 }))
  await wrapper.get('.master-search input').setValue('千')
  await wrapper.get('.master-search input').trigger('keyup.enter')
  await flushPromises()
  expect(mocks.list).toHaveBeenLastCalledWith('units', expect.objectContaining({ name: '千', page: 1 }))
})
