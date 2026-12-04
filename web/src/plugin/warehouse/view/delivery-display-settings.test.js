import { afterEach, expect, it, vi } from 'vitest'
import { h, reactive } from 'vue'
import { flushPromises, shallowMount } from '@vue/test-utils'
import Settings from './delivery-display-settings.vue'
import { DISPLAY_SETTING_KEY } from '../delivery-display'

const mocks = vi.hoisted(() => ({ user: null, route: null, setSelfSetting: vi.fn(), confirm: vi.fn(), success: vi.fn(), guard: null }))
vi.mock('@/api/user', () => ({ setSelfSetting: mocks.setSelfSetting }))
vi.mock('@/pinia/modules/user', () => ({ useUserStore: () => mocks.user }))
vi.mock('vue-router', () => ({ useRoute: () => mocks.route, RouterLink: { name: 'RouterLink', props: ['to'], template: '<a><slot /></a>' }, onBeforeRouteLeave: guard => { mocks.guard = guard } }))
vi.mock('element-plus', () => ({ ElMessage: { success: mocks.success }, ElMessageBox: { confirm: mocks.confirm } }))
let wrapper
function mountSettings(query = {}) {
  mocks.route = { query }
  mocks.user = reactive({ userInfo: { ID: 1, originSetting: { primaryColor: '#123456' } }, ResetUserInfo: vi.fn(function (value) { this.userInfo = { ...this.userInfo, ...value } }) })
  wrapper = shallowMount(Settings, { global: { directives: { loading: () => {} }, stubs: {
    RouterLink: false,
    draggable: { props: ['modelValue'], setup: (props, { slots }) => () => h('div', [
      ...(props.modelValue || []).map((element, index) => slots.item?.({ element, index })),
      slots.footer?.()
    ]) }
  } } })
  return wrapper.vm.$.setupState
}
afterEach(() => { wrapper?.unmount(); vi.clearAllMocks() })
it('keeps drafts local until successful self-setting persistence and preserves unrelated settings', async () => {
  const state = mountSettings()
  state.draft.list.columns = []
  state.draft.list.showActions = false
  expect(mocks.user.userInfo.originSetting[DISPLAY_SETTING_KEY]).toBeUndefined()
  mocks.setSelfSetting.mockResolvedValue({ code: 0 })
  await state.save()
  expect(mocks.setSelfSetting).toHaveBeenCalledWith({ [DISPLAY_SETTING_KEY]: expect.objectContaining({ list: { columns: [], widths: {}, showActions: false } }) })
  expect(mocks.user.userInfo.originSetting.primaryColor).toBe('#123456')
  expect(mocks.user.userInfo.originSetting[DISPLAY_SETTING_KEY].list.columns).toEqual([])
  expect(mocks.user.userInfo.originSetting[DISPLAY_SETTING_KEY].list.showActions).toBe(false)
  expect(state.dirty).toBe(false)
})
it('persists the report date default independently of the delivery list setting', async () => {
  const state = mountSettings()
  state.draft.dateDefault = 'today'
  state.draft.reconciliation.dateDefault = 'last7'
  mocks.setSelfSetting.mockResolvedValue({ code: 0 })
  await state.save()
  expect(mocks.user.userInfo.originSetting[DISPLAY_SETTING_KEY]).toMatchObject({
    dateDefault: 'today',
    reconciliation: { dateDefault: 'last7' }
  })
})
it('retains the draft and persisted settings when save fails', async () => {
  const state = mountSettings()
  state.draft.list.columns = []
  mocks.setSelfSetting.mockResolvedValue({ code: 7, msg: '保存失败' })
  await state.save()
  expect(mocks.user.ResetUserInfo).not.toHaveBeenCalled()
  expect(state.saveError).toBe('保存失败')
  expect(state.dirty).toBe(true)
})
it('discards old-account drafts and ignores an old-account save completing after account change', async () => {
  const state = mountSettings()
  let resolve
  mocks.setSelfSetting.mockReturnValue(new Promise(done => { resolve = done }))
  state.draft.list.columns = []
  const pending = state.save()
  mocks.user.userInfo = { ID: 2, originSetting: { [DISPLAY_SETTING_KEY]: ['status'] } }
  await flushPromises()
  expect(state.draft.list.columns).toEqual(['status'])
  resolve({ code: 0 })
  await pending
  expect(mocks.user.ResetUserInfo).not.toHaveBeenCalled()
  expect(mocks.success).not.toHaveBeenCalled()
  expect(mocks.user.userInfo.ID).toBe(2)
})
it('confirms unsaved route navigation and cancels leaving when dismissed', async () => {
  const state = mountSettings()
  expect(await mocks.guard()).toBe(true)
  state.draft.list.columns = []
  mocks.confirm.mockRejectedValue('cancel')
  expect(await mocks.guard()).toBe(false)
  mocks.confirm.mockResolvedValue('confirm')
  expect(await mocks.guard()).toBe(true)
})
it.each([
  [{}, '返回送货单', 'warehouseDelivery'],
  [{ from: 'reconciliation' }, '返回对账表', 'warehouseReconciliation']
])('links the settings page back to its business view', (query, label, name) => {
  mountSettings(query)
  const back = wrapper.getComponent({ name: 'RouterLink' })
  expect(back.text()).toBe(label)
  expect(back.props('to')).toEqual({ name })
})
it('refreshes external current-account settings only while the draft is clean', async () => {
  const state = mountSettings()
  mocks.user.userInfo.originSetting[DISPLAY_SETTING_KEY] = ['status']
  await flushPromises()
  expect(state.draft.list.columns).toEqual(['status'])
  expect(state.dirty).toBe(false)
  state.draft.list.columns = ['number']
  mocks.user.userInfo.originSetting[DISPLAY_SETTING_KEY] = ['department']
  await flushPromises()
  expect(state.draft.list.columns).toEqual(['number'])
  expect(state.dirty).toBe(true)
})

it('moves delivery filters between groups and changes their order without dragging', async () => {
  const state = mountSettings()
  const group = state.filterLists.basic
  const first = group[0]
  const second = group[1]
  await wrapper.get(`[aria-label="${first.label}下移"]`).trigger('click')
  expect(state.draft.filters.basic.slice(0, 2)).toEqual([second.key, first.key])
  await wrapper.get(`[aria-label="${first.label}移至更多筛选"]`).trigger('click')
  expect(state.draft.filters.more).toContain(first.key)
  expect(state.draft.filters.basic).not.toContain(first.key)
  expect(state.dirty).toBe(true)
  const datesGroup = state.filterLists.basic.some(field => field.key === 'dates') ? 'basic' : 'more'
  expect(state.filterLists[datesGroup].some(field => field.key === 'dates')).toBe(true)
})

it('reorders and groups reconciliation filters independently', async () => {
  const state = mountSettings()
  state.tab = 'reconciliation'
  await flushPromises()
  const first = state.reportFilterLists.basic[0]
  const second = state.reportFilterLists.basic[1]
  await wrapper.get(`[aria-label="${first.label}下移"]`).trigger('click')
  expect(state.draft.reconciliation.filters.basic.slice(0, 2)).toEqual([second.key, first.key])
  await wrapper.get(`[aria-label="${first.label}移至更多筛选"]`).trigger('click')
  expect(state.draft.reconciliation.filters.more).toContain(first.key)
  expect(state.draft.filters.basic).toEqual(state.filterLists.basic.map(field => field.key))
})

it('orders columns with buttons, keeps required columns and persists the account draft', async () => {
  const state = mountSettings()
  state.tab = 'detail'
  await flushPromises()
  const first = state.columnLists.detail[0]
  const second = state.columnLists.detail[1]
  await wrapper.get(`[aria-label="${first.label}右移"]`).trigger('click')
  expect(state.draft.detail.columns.slice(0, 2)).toEqual([second.key, first.key])
  const required = state.columnLists.detail.find(field => field.required)
  expect(state.canMoveColumn({ draggedContext: { element: required }, relatedContext: { list: state.spareLists.detail } })).toBe(false)
  mocks.setSelfSetting.mockResolvedValue({ code: 0 })
  await state.save()
  expect(mocks.user.userInfo.originSetting[DISPLAY_SETTING_KEY].detail.columns).toEqual(state.draft.detail.columns)
  expect(mocks.user.userInfo.originSetting.primaryColor).toBe('#123456')
})
