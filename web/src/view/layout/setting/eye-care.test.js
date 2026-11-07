import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'

const mocks = vi.hoisted(() => ({ save: vi.fn(), getUserInfo: vi.fn(), success: vi.fn(), error: vi.fn() }))
vi.mock('@/api/user', () => ({ setSelfSetting: mocks.save, getUserInfo: mocks.getUserInfo, login: vi.fn() }))
vi.mock('@/api/jwt', () => ({ jsonInBlacklist: vi.fn() }))
vi.mock('@/router/index', () => ({ default: {} }))
vi.mock('@/pinia/modules/router', () => ({ useRouterStore: vi.fn() }))
vi.mock('@vueuse/integrations/useCookies', () => ({ useCookies: () => ({ get: () => '' }) }))
vi.mock('element-plus', () => ({ ElMessage: { success: mocks.success, error: mocks.error }, ElLoading: {} }))
vi.mock('@vueuse/core', () => ({ useDark: () => ref(false), usePreferredDark: () => ref(false), useStorage: () => ref('') }))
vi.mock('@/utils/format', () => ({ setBodyPrimaryColor: vi.fn() }))
vi.mock('@/pinia', async () => ({ useAppStore: (await import('@/pinia/modules/app')).useAppStore }))

import { useAppStore } from '@/pinia/modules/app'
import Settings from './index.vue'

import { useUserStore } from '@/pinia/modules/user'
beforeEach(() => {
  setActivePinia(createPinia())
  mocks.save.mockReset().mockResolvedValue({ code: 0 })
  mocks.success.mockReset()
  mocks.error.mockReset()
})
afterEach(() => {
  mocks.getUserInfo.mockReset()
  document.documentElement.classList.remove('html-eye-care', 'html-grey', 'html-weakenss')
  document.documentElement.style.removeProperty('--eye-care-opacity')
  localStorage.clear()
})

it('previews the adjustable overlay without replacing existing accessibility modes and resets it', async () => {
  const app = useAppStore()
  app.config.eyeCare = true
  app.config.eyeCareStrength = 80
  app.config.grey = true
  await nextTick()
  expect(document.documentElement.classList.contains('html-eye-care')).toBe(true)
  expect(document.documentElement.classList.contains('html-grey')).toBe(true)
  expect(Number(document.documentElement.style.getPropertyValue('--eye-care-opacity'))).toBeCloseTo(0.24)
  app.config.eyeCare = false
  await nextTick()
  expect(document.documentElement.classList.contains('html-eye-care')).toBe(false)
  expect(app.config.eyeCareStrength).toBe(80)
  app.resetConfig()
  expect(app.config.eyeCareStrength).toBe(30)
})

it('serializes rapid changes and saves the latest appearance settings', async () => {
  let finishFirst
  mocks.save.mockImplementationOnce(() => new Promise(resolve => { finishFirst = resolve }))
  const app = useAppStore()
  const wrapper = shallowMount(Settings)
  app.config.eyeCare = true
  await nextTick()
  app.config.eyeCareStrength = 75
  await nextTick()
  expect(mocks.save).toHaveBeenCalledTimes(1)
  finishFirst({ code: 0 })
  await flushPromises()
  expect(mocks.save).toHaveBeenCalledTimes(2)
  expect(mocks.save.mock.calls[1][0]).toMatchObject({ eyeCare: true, eyeCareStrength: 75, darkMode: 'auto' })
  expect(JSON.parse(localStorage.getItem('originSetting'))).toMatchObject({ eyeCare: true, eyeCareStrength: 75 })
  wrapper.unmount()
})

it('restores the saved account settings and resets missing settings for another account', async () => {
  const app = useAppStore()
  const user = useUserStore()
  mocks.getUserInfo.mockResolvedValueOnce({ code: 0, data: { userInfo: { originSetting: { eyeCare: true, eyeCareStrength: 65, darkMode: 'dark' } } } })
  await user.GetUserInfo()
  await nextTick()
  expect(app.config).toMatchObject({ eyeCare: true, eyeCareStrength: 65, darkMode: 'dark' })
  expect(document.documentElement.classList.contains('html-eye-care')).toBe(true)
  mocks.getUserInfo.mockResolvedValueOnce({ code: 0, data: { userInfo: { originSetting: {} } } })
  await user.GetUserInfo()
  await nextTick()
  expect(app.config).toMatchObject({ eyeCare: false, eyeCareStrength: 30 })
  expect(document.documentElement.classList.contains('html-eye-care')).toBe(false)
})
