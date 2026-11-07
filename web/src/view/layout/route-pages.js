import { cloneVNode, defineComponent, markRaw, provide, shallowReactive, shallowReadonly, shallowRef } from 'vue'
import { routeLocationKey, routerViewLocationKey } from 'vue-router'
import { emitter } from '@/utils/bus'
import { routeTabKey, snapshotRoute } from '@/utils/route-state'

// The cache key is stable for the lifetime of a page, even when a draft gains an ID.
export function createRoutePages() {
  const pages = shallowReactive(new Map())
  let sequence = 0
  function get(component, route) {
    if (!component) return
    const identity = routeTabKey(route)
    if (!pages.has(identity)) {
      const ownRoute = shallowReactive(snapshotRoute(route))
      const name = `RouteTab${++sequence}`
      const page = markRaw(defineComponent({
        name,
        setup() {
          provide(routeLocationKey, shallowReadonly(ownRoute))
          provide(routerViewLocationKey, shallowRef(ownRoute))
          return () => cloneVNode(component)
        }
      }))
      pages.set(identity, { name, page, ownRoute, key: name })
    }
    return pages.get(identity)
  }
  function migrate(from, to) {
    const oldKey = routeTabKey(from), newKey = routeTabKey(to)
    const page = pages.get(oldKey)
    if (!page || oldKey === newKey || pages.has(newKey)) return false
    pages.delete(oldKey)
    pages.set(newKey, page)
    Object.assign(page.ownRoute, snapshotRoute(to))
    return true
  }
  return { pages, get, migrate }
}

export function installRoutePageMigration(router, routePages) {
  let pending
  const request = ({ from, to }) => {
    pending = { from: routeTabKey(from), to: routeTabKey(router.resolve(to)) }
  }
  emitter.on('migrateRouteTab', request)
  const removeHook = router.afterEach((to, from, failure) => {
    if (!failure && pending?.from === routeTabKey(from) && pending.to === routeTabKey(to)) {
      routePages.migrate(from, to)
    }
    pending = undefined
  })
  return () => {
    emitter.off('migrateRouteTab', request)
    removeHook()
  }
}
