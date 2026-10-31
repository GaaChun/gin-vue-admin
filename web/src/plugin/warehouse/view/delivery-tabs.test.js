import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, KeepAlive, markRaw, provide, reactive, shallowReadonly } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, routeLocationKey } from 'vue-router'
import Tabs from '@/view/layout/tabs/index.vue'
import Delivery from './delivery.vue'
import { routeTabKey, snapshotRoute } from '@/utils/route-state'
import { registerTabClose } from '@/utils/tab-close'

const mocks = vi.hoisted(() => ({ request: vi.fn(), userStore: null }))
vi.mock('element-plus', () => ({
  ElMessage: { error: vi.fn(), success: vi.fn(), warning: vi.fn() },
  ElMessageBox: { confirm: vi.fn(async () => {}) }
}))
vi.mock('@/pinia/modules/user', () => ({ useUserStore: () => mocks.userStore }))
vi.mock('@/api/user', () => ({ getUserList: vi.fn(async () => ({ code: 0, data: { list: [] } })), setSelfSetting: vi.fn(async () => ({ code: 0 })) }))
vi.mock('../api/common', () => ({
  request: mocks.request,
  allOptions: vi.fn(async () => []),
  idOf: value => value?.ID ?? value?.id,
  pageSequenceNumber: (index, page, pageSize) => (page - 1) * pageSize + index + 1,
  showError: vi.fn()
}))
vi.mock('../api/table-widths', () => ({ getTableWidths: vi.fn(async () => ({})), saveTableWidths: vi.fn(async () => ({})) }))
vi.mock('../components/delivery-material-picker.vue', () => ({ default: { template: '<div />' } }))
vi.mock('../components/material-filter.vue', () => ({ default: { template: '<div />' } }))

const documentRoute = (id, query = {}) => ({ name: 'warehouseDelivery', query: { whDelivery: '1', whId: String(id), ...query } })
const draftRoute = (query = {}) => ({ name: 'warehouseDelivery', query: { whDelivery: '1', whNew: '1', ...query } })
const stubs = {
  'el-tabs': { template: '<div><slot /></div>' },
  'el-tab-pane': { template: '<div><slot name="label" /></div>' },
  'el-table': { template: '<div />' }
}
let wrapper
const unregister = []
beforeEach(() => {
  sessionStorage.clear()
  mocks.userStore = reactive({ userInfo: { ID: 1, authority: { defaultRouter: 'dashboard' }, originSetting: {} } })
  mocks.request.mockImplementation(async ({ url, params }) => {
    if (url.endsWith('/reserveNumber')) return { number: 'SK260101000020', token: 'copy-reservation' }
    if (url.endsWith('/list')) return { list: [], total: 0, page: 1, pageSize: 20 }
    if (url.endsWith('/detail')) return {
      note: { id: Number(params.id), version: 1, number: 'SK260101000010', status: 'draft', brandId: 2, department: '原单部门', deliveredAt: '2026-01-01T00:00:00Z' },
      details: []
    }
    throw new Error(`Unexpected request: ${url}`)
  })
})
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  for (const dispose of unregister.splice(0)) dispose()
  sessionStorage.clear()
  vi.clearAllMocks()
})

async function setupTabs(initial, delivery = false) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'dashboard', component: { template: '<div />' } },
      { path: '/delivery', name: 'warehouseDelivery', meta: { title: '送货单' }, component: Delivery }
    ]
  })
  await router.push(initial)
  await router.isReady()
  const pages = new Map()
  const Harness = defineComponent({
    setup() {
      return () => {
        const route = router.currentRoute.value
        const key = routeTabKey(route)
        if (!pages.has(key)) {
          const ownRoute = snapshotRoute(route)
          pages.set(key, markRaw(defineComponent({
            setup() {
              provide(routeLocationKey, shallowReadonly(ownRoute))
              return () => h(Delivery)
            }
          })))
        }
        return h('div', [h(Tabs), delivery ? h(KeepAlive, {}, () => h(pages.get(key), { key })) : null])
      }
    }
  })
  wrapper = mount(Harness, { global: { plugins: [router], stubs } })
  await flushPromises()
  return {
    router,
    tabs: wrapper.findComponent(Tabs).vm.$.setupState,
    editor: () => wrapper.findAllComponents(Delivery).find(component => component.vm.$.setupState.viewRouteKey === router.currentRoute.value.fullPath)?.vm.$.setupState
  }
}

it('retains a copied new delivery and its draft when switching to its already-open source tab', async () => {
  const { router, tabs, editor } = await setupTabs(documentRoute(10), true)
  await editor().copyDocument()
  await flushPromises()
  const copiedRoute = snapshotRoute(router.currentRoute.value)
  expect(copiedRoute.query).toEqual({ whDelivery: '1', whNew: '1' })
  expect(editor().form.department).toBe('原单部门')
  editor().form.department = '复制后未保存的部门'
  await flushPromises()

  await router.push(documentRoute(10))
  await flushPromises()
  expect(tabs.historys.map(routeTabKey)).toContain(routeTabKey(copiedRoute))
  expect(JSON.parse(sessionStorage.getItem('warehouse.delivery.1.draft.new')).form.department).toBe('复制后未保存的部门')

  await router.push(copiedRoute)
  await flushPromises()
  expect(editor().form.department).toBe('复制后未保存的部门')
  expect(editor().closePromptOpen).toBe(false)
  const closing = tabs.removeTab(routeTabKey(copiedRoute))
  await flushPromises()
  expect(editor().closePromptOpen).toBe(true)
  editor().finishClosePrompt(false)
  await closing
  expect(tabs.historys.map(routeTabKey)).toContain(routeTabKey(copiedRoute))

  const discarded = tabs.removeTab(routeTabKey(copiedRoute))
  await flushPromises()
  editor().finishClosePrompt(true)
  await discarded
  await flushPromises()
  expect(tabs.historys.map(routeTabKey)).not.toContain(routeTabKey(copiedRoute))
  expect(sessionStorage.getItem('warehouse.delivery.1.draft.new')).toBeNull()
})

it('distinguishes same-name query contexts and still replaces only a newly saved draft tab', async () => {
  const { router, tabs } = await setupTabs(documentRoute(10, { scope: 'first' }))
  await router.push(documentRoute(10, { scope: 'second' }))
  await flushPromises()
  await router.push(draftRoute({ scope: 'second' }))
  await flushPromises()
  const copiedRoute = snapshotRoute(router.currentRoute.value)
  await router.push(documentRoute(10, { scope: 'second' }))
  await flushPromises()
  expect(tabs.historys.filter(tab => tab.name === 'warehouseDelivery')).toHaveLength(3)
  expect(tabs.historys.map(routeTabKey)).toContain(routeTabKey(copiedRoute))

  await router.push(copiedRoute)
  await flushPromises()
  await router.push(documentRoute(20, { scope: 'second' }))
  await flushPromises()
  expect(tabs.historys.filter(tab => tab.name === 'warehouseDelivery')).toHaveLength(3)
  expect(tabs.historys.map(routeTabKey)).not.toContain(routeTabKey(copiedRoute))
  expect(tabs.historys.map(routeTabKey)).toEqual(expect.arrayContaining([
    routeTabKey(documentRoute(10, { scope: 'first' })),
    routeTabKey(documentRoute(10, { scope: 'second' })),
    routeTabKey(documentRoute(20, { scope: 'second' }))
  ]))
})

it('switching tabs never runs explicit-close guards and closing respects cancellation', async () => {
  const { router, tabs } = await setupTabs(documentRoute(10))
  await router.push(draftRoute())
  await flushPromises()
  const draft = snapshotRoute(router.currentRoute.value)
  const beforeClose = vi.fn(() => false)
  const closed = vi.fn()
  unregister.push(registerTabClose(draft, { beforeClose, closed }))
  await router.push(documentRoute(10))
  await flushPromises()
  expect(beforeClose).not.toHaveBeenCalled()
  expect(closed).not.toHaveBeenCalled()
  await tabs.removeTab(routeTabKey(draft))
  expect(beforeClose).toHaveBeenCalledTimes(1)
  expect(closed).not.toHaveBeenCalled()
  expect(tabs.historys.map(routeTabKey)).toContain(routeTabKey(draft))
  beforeClose.mockReturnValue(true)
  await tabs.removeTab(routeTabKey(draft))
  expect(closed).toHaveBeenCalledTimes(1)
  expect(tabs.historys.map(routeTabKey)).not.toContain(routeTabKey(draft))
})
