<template>
  <div ref="tabsRoot" class="gva-tabs">
    <el-tabs
      v-model="activeValue"
      type="card"
      class="bg-white text-slate-700 dark:text-slate-500 dark:bg-slate-900 pt-1"
      @contextmenu.prevent="openContextMenu($event)"
      @tab-click="changeTab"
      @tab-remove="removeTab"
      @click.middle.prevent="middleCloseTab($event)"
    >
      <el-tab-pane
        v-for="item in historys"
        :key="getFmtString(item)"
        :label="item.meta.title"
        :name="getFmtString(item)"
        :tab="item"
        :closable="!isHomeTab(item)"
        class="border-none"
      >
        <template #label>
          <span
            :tab="item"
            :class="
              activeValue === getFmtString(item)
                ? 'text-active'
                : 'text-gray-600 dark:text-slate-400 '
            "
            ><i
              :class="
                activeValue === getFmtString(item)
                  ? 'text-active'
                  : 'text-gray-600 dark:text-slate-400'
              "
            />
            {{ fmtTitle(item.meta.title, item) }}</span
          >
        </template>
      </el-tab-pane>
    </el-tabs>

    <!--自定义右键菜单html代码-->
    <ul
      v-show="contextMenuVisible"
      :style="{ left: left + 'px', top: top + 'px' }"
      class="contextmenu"
    >
      <li @click="closeAll">关闭所有</li>
      <li @click="closeLeft">关闭左侧</li>
      <li @click="closeRight">关闭右侧</li>
      <li @click="closeOther">关闭其他</li>
    </ul>
  </div>
</template>

<script setup>
  import { emitter } from '@/utils/bus.js'
  import { computed, onMounted, onUnmounted, ref, watch, nextTick } from 'vue'
  import { isNavigationFailure, useRoute, useRouter } from 'vue-router'
  import { useUserStore } from '@/pinia/modules/user'
  import { fmtTitle } from '@/utils/fmtRouterTitle'
  import { accountIdentity, isCreatedEditorRoute, routeTabKey, snapshotRoute } from '@/utils/route-state'
  import { completeTabClose, prepareTabClose } from '@/utils/tab-close'
  import { ElMessage } from 'element-plus'
  import Sortable from 'sortablejs'

  defineOptions({
    name: 'HistoryComponent'
  })

  const route = useRoute()
  const router = useRouter()

  const getFmtString = routeTabKey
  let previousRoute = snapshotRoute(route)
  let pendingMigration
  function captureMigration({ from, to }) {
    pendingMigration = { from: routeTabKey(from), to: routeTabKey(router.resolve(to)) }
  }
  const listeners = []
  const listen = (event, handler) => {
    emitter.on(event, handler)
    listeners.push([event, handler])
  }
  listen('migrateRouteTab', captureMigration)
  const removeMigrationHook = router.afterEach((to, from, failure) => {
    if (failure) pendingMigration = undefined
  })

  const historys = ref([])
  const tabsRoot = ref(null)
  let sortable
  const activeValue = ref('')
  const contextMenuVisible = ref(false)

  const userStore = useUserStore()

  const left = ref(0)
  const top = ref(0)
  const isCollapse = ref(false)
  const isMobile = ref(false)
  const rightActive = ref('')
  const defaultRouter = computed(
    () => userStore.userInfo.authority.defaultRouter
  )
  const openContextMenu = (e) => {
    if (historys.value.length === 1 && route.name === defaultRouter.value) {
      return false
    }
    let id = ''
    if (e.srcElement.nodeName === 'SPAN') {
      id = e.srcElement.offsetParent.id
    } else {
      id = e.srcElement.id
    }
    if (id) {
      contextMenuVisible.value = true

      left.value = e.clientX
      top.value = e.clientY + 10
      rightActive.value = id.substring(4)
    }
  }
  let closingTabs = false
  const homeTab = () => ({ name: defaultRouter.value, meta: { title: '首页' }, query: {}, params: {} })
  const isHomeTab = (item) => getFmtString(item) === getFmtString(homeTab())
  const closeTabs = async (targets, fallback) => {
    targets = targets.filter(item => !isHomeTab(item))
    if (closingTabs || !targets.length) return
    closingTabs = true
    const owner = accountIdentity(userStore.userInfo)
    try {
      if (!(await prepareTabClose(targets)) || owner !== accountIdentity(userStore.userInfo)) return
      const keys = new Set(targets.map(getFmtString))
      const remaining = historys.value.filter(item => !keys.has(getFmtString(item)))
      if (keys.has(getFmtString(route))) {
        const next = fallback || remaining.at(-1) || homeTab()
        if (getFmtString(router.resolve(next)) !== getFmtString(route)) {
          const failure = await router.push(next)
          if (isNavigationFailure(failure)) return
        }
      }
      if (owner !== accountIdentity(userStore.userInfo)) return
      completeTabClose(targets)
      emitter.emit('tabsClosed', [...keys])
      historys.value = historys.value.filter(item => !keys.has(getFmtString(item)))
      if (!historys.value.length) historys.value = [homeTab()]
      setTab(route)
      sessionStorage.setItem('historys', JSON.stringify(historys.value))
      contextMenuVisible.value = false
    } catch (error) {
      ElMessage.error(error.message || '关闭标签失败，内容已保留')
    } finally { closingTabs = false }
  }
  const closeAll = () => closeTabs([...historys.value], homeTab())
  const closeLeft = () => {
    const index = historys.value.findIndex(item => getFmtString(item) === rightActive.value)
    if (index >= 0) return closeTabs(historys.value.slice(0, index), historys.value[index])
  }
  const closeRight = () => {
    const index = historys.value.findIndex(item => getFmtString(item) === rightActive.value)
    if (index >= 0) return closeTabs(historys.value.slice(index + 1), historys.value[index])
  }
  const closeOther = () => {
    const selected = historys.value.find(item => getFmtString(item) === rightActive.value)
    if (selected) return closeTabs(historys.value.filter(item => item !== selected), selected)
  }
  const isSame = (first, second) => routeTabKey(first) === routeTabKey(second)
  const setTab = (route) => {
    if (!historys.value.some((item) => isSame(item, route))) {
      const obj = {}
      obj.name = route.name
      obj.meta = { ...route.meta }
      delete obj.meta.matched
      obj.query = route.query
      obj.params = route.params
      obj.hash = route.hash || ''
      historys.value.push(obj)
    }
    window.sessionStorage.setItem('activeValue', getFmtString(route))
  }

  const historyMap = ref({})

  const changeTab = (TabsPaneContext) => {
    const name = TabsPaneContext?.props?.name
    if (!name) return
    const tab = historyMap.value[name]
    router.push({
      name: tab.name,
      query: tab.query,
      params: tab.params,
      hash: tab.hash || ''
    })
  }
  const removeTab = (tab) => {
    const index = historys.value.findIndex(item => getFmtString(item) === tab)
    if (index < 0) return
    return closeTabs([historys.value[index]], historys.value[index + 1] || historys.value[index - 1])
  }

  watch(
    () => contextMenuVisible.value,
    () => {
      if (contextMenuVisible.value) {
        document.body.addEventListener('click', () => {
          contextMenuVisible.value = false
        })
      } else {
        document.body.removeEventListener('click', () => {
          contextMenuVisible.value = false
        })
      }
    }
  )

  watch(
    () => route.fullPath,
    () => {
      const to = route
      if (to.name === 'Login' || to.name === 'Reload') {
        return
      }
      const migrating = pendingMigration?.from === routeTabKey(previousRoute) && pendingMigration.to === routeTabKey(to)
      pendingMigration = undefined
      // Opening another document is a tab switch, not necessarily a save.
      if (!historys.value.some(item => isSame(item, to)) &&
          (migrating || (previousRoute.query?.whDelivery !== '1' && isCreatedEditorRoute(previousRoute, to)))) {
        historys.value = historys.value.filter(item => !isSame(item, previousRoute))
      }
      previousRoute = snapshotRoute(to)
      historys.value = historys.value.filter((item) => !item.meta.closeTab)
      setTab(to)
      sessionStorage.setItem('historys', JSON.stringify(historys.value))
      activeValue.value = window.sessionStorage.getItem('activeValue')
    },
    { flush: 'post' }
  )

  watch(
    () => historys.value,
    () => {
      sessionStorage.setItem('historys', JSON.stringify(historys.value))
      historyMap.value = {}
      historys.value.forEach((item) => {
        historyMap.value[getFmtString(item)] = item
      })
      emitter.emit('setKeepAlive', historys.value)
    },
    {
      deep: true
    }
  )

  const initPage = () => {
    // 全局监听 关闭当前页面函数
    listen('closeThisPage', () => {
      removeTab(getFmtString(route))
    })
    // 全局监听 关闭所有页面函数
    listen('closeAllPage', () => {
      closeAll()
    })
    listen('mobile', (data) => {
      isMobile.value = data
    })
    listen('collapse', (data) => {
      isCollapse.value = data
    })

    listen('setQuery', (data) => {
      const index = historys.value.findIndex(
        (item) => getFmtString(item) === activeValue.value
      )
      historys.value[index].query = data
      activeValue.value = getFmtString(historys.value[index])
      const currentUrl = window.location.href.split('?')[0]
      const currentSearchParams = new URLSearchParams(data).toString()
      window.history.replaceState(
        {},
        '',
        `${currentUrl}?${currentSearchParams}`
      )
      sessionStorage.setItem('historys', JSON.stringify(historys.value))
    })

    listen('switchTab', async (data) => {
      const index = historys.value.findIndex((item) => item.name === data.name)
      if (index < 0) {
        return
      }
      for (const key in data.query) {
        data.query[key] = String(data.query[key])
      }
      for (const key in data.params) {
        data.params[key] = String(data.params[key])
      }

      historys.value[index].query = data.query || {}
      historys.value[index].params = data.params || {}
      await nextTick()
      router.push(historys.value[index])
    })
    const owner = accountIdentity(userStore.userInfo)
    if (sessionStorage.getItem('historyOwner') !== owner) {
      sessionStorage.removeItem('historys')
      sessionStorage.removeItem('activeValue')
      sessionStorage.setItem('historyOwner', owner)
    }
    const initHistorys = [
      {
        name: defaultRouter.value,
        meta: {
          title: '首页'
        },
        query: {},
        params: {}
      }
    ]
    historys.value =
      JSON.parse(sessionStorage.getItem('historys')) || initHistorys
    if (!historys.value.some(isHomeTab)) historys.value.unshift(homeTab())
    setTab(route)
    if (!window.sessionStorage.getItem('activeValue')) {
      activeValue.value = getFmtString(route)
    } else {
      activeValue.value = window.sessionStorage.getItem('activeValue')
    }
    if (window.sessionStorage.getItem('needCloseAll') === 'true') {
      closeAll()
      window.sessionStorage.removeItem('needCloseAll')
    }
  }
  initPage()

  onMounted(() => {
    const nav = tabsRoot.value?.querySelector('.el-tabs__nav')
    if (!nav) return
    sortable = Sortable.create(nav, {
      draggable: '.el-tabs__item',
      onEnd({ oldIndex, newIndex, item }) {
        if (oldIndex == null || newIndex == null || oldIndex === newIndex) return
        // Restore the DOM before Vue applies the corresponding reactive reorder.
        nav.insertBefore(item, nav.children[oldIndex + (newIndex < oldIndex ? 1 : 0)] || null)
        const reordered = [...historys.value]
        reordered.splice(newIndex, 0, reordered.splice(oldIndex, 1)[0])
        historys.value = reordered
      }
    })
  })

  onUnmounted(() => {
    sortable?.destroy()
    removeMigrationHook()
    listeners.forEach(([event, handler]) => emitter.off(event, handler))
  })

  const middleCloseTab = (e) => {
    if (historys.value.length === 1 && route.name === defaultRouter.value) {
      return false
    }
    let id = ''
    if (e.srcElement.nodeName === 'SPAN') {
      id = e.srcElement.offsetParent.id
    } else {
      id = e.srcElement.id
    }
    if (id) {
      removeTab(id.substring(4))
    }
  }
</script>

<style lang="scss" scoped>
  .contextmenu {
    @apply bg-white dark:bg-slate-900 w-28 m-0 py-2.5 px-0 border border-gray-200 text-sm shadow-md rounded absolute z-50 border-solid dark:border-slate-800;
  }

  .contextmenu li {
    @apply text-slate-700 dark:text-slate-200 text-base list-none px-4 py-1.5 hover:bg-gray-100 dark:hover:bg-gray-600 cursor-pointer;
  }

  $base-tag-item-height: 4rem;

  .gva-tabs {
    ::v-deep(.el-tabs--card > .el-tabs__header) {
      border: none;
    }
    ::v-deep(.el-tabs__nav-scroll) {
      padding: 4px 4px;
    }

    ::v-deep(.el-tabs__nav) {
      border: 0;
    }

    ::v-deep(.el-tabs__header) {
      border-bottom: 0;
    }
    ::v-deep(.el-tabs__item) {
      box-sizing: border-box;
      border: 1px solid var(--el-border-color-darker);
      background-color: var(--el-bg-color);
      border-radius: 2px;
      margin-right: 5px;
      margin-left: 2px;
      transition: padding 0.3s cubic-bezier(0.645, 0.045, 0.355, 1) !important;
      height: 34px;
      &.is-active {
        border: 1px solid var(--el-color-primary);
      }
    }
    ::v-deep(.el-tabs__item):first-child {
      border: 1px solid var(--el-border-color-darker);
      &.is-active {
        border: 1px solid var(--el-color-primary);
      }
    }
  }
</style>
