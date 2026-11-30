import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, KeepAlive, onUnmounted, reactive } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import Tabs from '@/view/layout/tabs/index.vue'
import Delivery from './delivery.vue'
import { routeTabKey, snapshotRoute } from '@/utils/route-state'
import { registerTabClose } from '@/utils/tab-close'
import { createRoutePages, installRoutePageMigration } from '@/view/layout/route-pages'
import { emitter } from '@/utils/bus'
import { fmtTitle } from '@/utils/fmtRouterTitle'

const mocks = vi.hoisted(() => ({ request: vi.fn(), userStore: null, sortable: null }))
vi.mock('element-plus', () => ({
  ElMessage: { error: vi.fn(), success: vi.fn(), warning: vi.fn() },
  ElMessageBox: { confirm: vi.fn(async () => {}) }
}))
vi.mock('@/pinia/modules/user', () => ({ useUserStore: () => mocks.userStore }))
vi.mock('sortablejs', () => ({ default: { create: vi.fn((element, options) => { mocks.sortable = { element, ...options }; return { destroy: vi.fn() } }) } }))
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
  'el-tabs': { template: '<div class="el-tabs__nav"><slot /></div>' },
  'el-tab-pane': { template: '<div class="el-tabs__item"><slot name="label" /></div>' },
  'el-table': { template: '<div />' },
  'el-autocomplete': { props: ['modelValue'], template: '<input class="department-input" :value="modelValue" />' }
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
  const pages = createRoutePages()
  const Harness = defineComponent({
    setup() {
      const dispose = installRoutePageMigration(router, pages)
      onUnmounted(dispose)
      return () => {
        const route = router.currentRoute.value
        const page = pages.get(h(Delivery), route)
        return h('div', [h(Tabs), delivery ? h(KeepAlive, {}, () => h(page.page, { key: page.key })) : null])
      }
    }
  })
  wrapper = mount(Harness, { attachTo: document.body, global: { plugins: [router], stubs } })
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
  expect(copiedRoute.query).toEqual({ whDelivery: '1', whNew: '1', whCopy: expect.any(String) })
  const copiedDraftKey = `warehouse.delivery.1.draft.new.${copiedRoute.query.whCopy}`
  expect(editor().form.department).toBe('原单部门')
  editor().form.department = '复制后未保存的部门'
  await flushPromises()

  await router.push(documentRoute(10))
  await flushPromises()
  expect(tabs.historys.map(routeTabKey)).toContain(routeTabKey(copiedRoute))
  expect(JSON.parse(sessionStorage.getItem(copiedDraftKey)).form.department).toBe('复制后未保存的部门')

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
  expect(sessionStorage.getItem(copiedDraftKey)).toBeNull()
})

it('keeps the original new draft, unsaved source and multiple copied drafts isolated', async () => {
  const { router, tabs, editor } = await setupTabs(draftRoute(), true)
  editor().form.department = '原新建草稿'
  await router.push(documentRoute(10))
  await flushPromises()
  editor().form.department = '原单未保存'
  await editor().copyDocument('full')
  await flushPromises()
  const first = snapshotRoute(router.currentRoute.value)
  expect(editor().form.department).toBe('原单未保存')
  editor().form.department = '第一份草稿'
  await router.push(documentRoute(10))
  await flushPromises()
  expect(editor().form.department).toBe('原单未保存')
  await editor().copyDocument('header')
  await flushPromises()
  const second = snapshotRoute(router.currentRoute.value)
  expect(second.query.whCopy).not.toBe(first.query.whCopy)
  editor().form.department = '第二份草稿'
  await router.push(draftRoute())
  await flushPromises()
  expect(editor().form.department).toBe('原新建草稿')
  await router.push(first)
  await flushPromises()
  expect(editor().form.department).toBe('第一份草稿')
  await router.push(second)
  await flushPromises()
  expect(editor().form.department).toBe('第二份草稿')
  expect(tabs.historys.map(routeTabKey)).toEqual(expect.arrayContaining([routeTabKey(draftRoute()), routeTabKey(first), routeTabKey(second)]))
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
  emitter.emit('migrateRouteTab', { from: copiedRoute, to: documentRoute(20, { scope: 'second' }) })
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

it('keeps the home tab when closing it directly or closing all other tabs', async () => {
  const { tabs } = await setupTabs(documentRoute(10))
  const homeKey = routeTabKey({ name: 'dashboard', query: {}, params: {} })
  const beforeClose = vi.fn(() => true)
  unregister.push(registerTabClose({ name: 'dashboard', query: {}, params: {} }, { beforeClose }))
  await tabs.removeTab(homeKey)
  expect(tabs.historys.map(routeTabKey)).toContain(homeKey)
  await tabs.closeAll()
  await flushPromises()
  expect(tabs.historys.map(routeTabKey)).toEqual([homeKey])
  expect(beforeClose).not.toHaveBeenCalled()
})

it('preserves reordered tab identities and restores the order from session storage', async () => {
  const { router, tabs } = await setupTabs(documentRoute(10))
  await router.push(documentRoute(20))
  await flushPromises()
  const before = tabs.historys.map(routeTabKey)
  const nav = mocks.sortable.element
  const moved = nav.children[2]
  nav.insertBefore(moved, nav.children[0])
  mocks.sortable.onEnd({ oldIndex: 2, newIndex: 0, item: moved })
  await flushPromises()
  const expected = [before[2], before[0], before[1]]
  expect(tabs.historys.map(routeTabKey)).toEqual(expected)
  expect(JSON.parse(sessionStorage.getItem('historys')).map(routeTabKey)).toEqual(expected)
  expect(nav.children[0]).toBe(moved)
  wrapper.unmount()
  const restored = await setupTabs(documentRoute(20))
  expect(restored.tabs.historys.map(routeTabKey)).toEqual(expected)
})

it('migrates the actual draft instance, focus and close guard to the saved ID', async () => {
  const originalRequest = mocks.request.getMockImplementation()
  let finishCreate
  let stored
  mocks.request.mockImplementation(args => {
    if (args.url.endsWith('/create')) return new Promise(resolve => { finishCreate = resolve })
    if (args.url.endsWith('/update')) {
      stored = {
        note: { id: 20, version: 2, number: 'SK260101000020', status: 'draft', brandId: 2, department: args.data.department, deliveredAt: args.data.deliveredAt },
        details: args.data.details.map(detail => ({ ...detail, id: 101, materialCodeSnapshot: 'M7', unitNameSnapshot: '件' }))
      }
      return Promise.resolve(stored)
    }
    if (args.url.endsWith('/detail') && Number(args.params.id) === 20 && stored) return Promise.resolve(stored)
    return originalRequest(args)
  })
  const { router, tabs, editor } = await setupTabs(draftRoute(), true)
  const instance = wrapper.findComponent(Delivery).vm.$
  const state = editor()
  state.form.brandId = 2
  state.form.deliveredAt = '2026-01-01'
  state.form.department = '保存前'
  Object.assign(state.rows[0], { materialId: 7, materialUnitId: 8, quantity: '1', unitPrice: '2', amount: '2' })
  await flushPromises()
  const input = wrapper.find('.department-input').element
  input.focus()
  const saving = state.save()
  state.form.department = '保存期间的新修改'
  finishCreate({
    note: { id: 20, version: 1, number: 'SK260101000020', status: 'draft', brandId: 2, department: '保存前', deliveredAt: '2026-01-01T00:00:00Z' },
    details: [{ id: 101 }]
  })
  await saving
  await flushPromises()
  expect(router.currentRoute.value.query).toEqual({ whDelivery: '1', whId: '20' })
  expect(wrapper.findComponent(Delivery).vm.$).toBe(instance)
  expect(wrapper.find('.department-input').element).toBe(input)
  expect(document.activeElement).toBe(input)
  expect(editor().form.department).toBe('保存期间的新修改')
  expect(editor().dirty).toBe(true)
  expect(tabs.historys.map(routeTabKey)).not.toContain(routeTabKey(draftRoute()))
  expect(tabs.historys.map(routeTabKey)).toContain(routeTabKey(documentRoute(20)))
  const savedTab = tabs.historys.find(tab => routeTabKey(tab) === routeTabKey(documentRoute(20)))
  expect(fmtTitle(savedTab.meta.title, savedTab)).toBe('送货单-编辑')

  const closing = tabs.removeTab(routeTabKey(documentRoute(20)))
  await flushPromises()
  expect(editor().closePromptOpen).toBe(true)
  editor().finishClosePrompt(false)
  await closing
  await editor().save()
  expect(mocks.request).toHaveBeenCalledWith(expect.objectContaining({
    url: '/warehouse/delivery/update',
    data: expect.objectContaining({ id: 20, version: 1, department: '保存期间的新修改' })
  }))

  await router.push(draftRoute())
  await flushPromises()
  expect(wrapper.findComponent(Delivery).vm.$).not.toBe(instance)
  await router.push(documentRoute(20))
  await flushPromises()
  expect(wrapper.findComponent(Delivery).vm.$).toBe(instance)
  expect(editor().form.department).toBe('保存期间的新修改')
  wrapper.unmount()
  const reloaded = await setupTabs(documentRoute(20), true)
  expect(reloaded.editor().note.id).toBe(20)
  expect(reloaded.editor().form.department).toBe('保存期间的新修改')
})

it('does not mistake opening a different document for saving a draft', async () => {
  const { router, tabs, editor } = await setupTabs(draftRoute(), true)
  editor().form.department = '尚未保存'
  await flushPromises()
  await router.push(documentRoute(10))
  await flushPromises()
  expect(tabs.historys.map(routeTabKey)).toEqual(expect.arrayContaining([
    routeTabKey(draftRoute()), routeTabKey(documentRoute(10))
  ]))
  await router.push(draftRoute())
  await flushPromises()
  expect(editor().form.department).toBe('尚未保存')
})
