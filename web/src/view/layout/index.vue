<template>
  <div
    class="bg-gray-50 text-slate-700 dark:text-slate-500 dark:bg-slate-800 w-screen h-screen"
  >
    <el-watermark
      v-if="config.show_watermark"
      :font="font"
      :z-index="9999"
      :gap="[180, 150]"
      class="!absolute !inset-0 !pointer-events-none"
      :content="userStore.userInfo.nickName"
    />
    <gva-header @open-menu="menuOpen = true" />
    <div class="flex flex-row w-full gva-container pt-16 box-border !h-full shell-container" :class="{ 'shell-container--mobile': device === 'mobile' }">
      <gva-aside
        v-if="
          device !== 'mobile' && (config.side_mode === 'normal' ||
          config.side_mode === 'sidebar')
        "
      />
      <gva-aside
        v-if="config.side_mode === 'combination' && device !== 'mobile'"
        mode="normal"
      />
      <el-drawer
        v-if="device === 'mobile'"
        v-model="menuOpen"
        title="导航菜单"
        direction="ltr"
        size="min(85vw, 320px)"
        append-to-body
        @closed="restoreMenuFocus"
      >
        <header-tools />
        <gva-aside class="mobile-navigation" @select="menuOpen = false" />
      </el-drawer>
      <div class="flex-1 w-0 h-full">
        <gva-tabs v-if="config.showTabs" v-show="device !== 'mobile'" :key="cacheOwner" />
        <div
          class="overflow-auto px-2 shell-content"
          :class="config.showTabs && device !== 'mobile' ? 'gva-container2' : 'gva-container pt-1'"
        >
          <router-view v-if="reloadFlag" v-slot="{ Component, route }">
            <div
              id="gva-base-load-dom"
              class="gva-body-h bg-gray-50 dark:bg-slate-800"
            >
              <transition
                mode="out-in"
                :name="route.meta.transitionType || config.transition_type"
              >
                <keep-alive :key="cacheOwner" :include="cachedPageNames">
                  <component :is="routePage(Component, route)?.page" :key="routePage(Component, route)?.key" />
                </keep-alive>
              </transition>
            </div>
          </router-view>
          <BottomInfo />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
  import GvaAside from '@/view/layout/aside/index.vue'
  import GvaHeader from '@/view/layout/header/index.vue'
  import HeaderTools from '@/view/layout/header/tools.vue'
  import useResponsive from '@/hooks/responsive'
  import GvaTabs from './tabs/index.vue'
  import BottomInfo from '@/components/bottomInfo/bottomInfo.vue'
  import { emitter } from '@/utils/bus.js'
  import { computed, onUnmounted, ref, onMounted, nextTick, reactive, watch, watchEffect } from 'vue'
  import { useRouter, useRoute } from 'vue-router'
  import { useRouterStore } from '@/pinia/modules/router'
  import { useUserStore } from '@/pinia/modules/user'
  import { useAppStore } from '@/pinia'
  import { storeToRefs } from 'pinia'
  import { accountIdentity, routeTabKey } from '@/utils/route-state'
  import { createRoutePages, installRoutePageMigration } from './route-pages'
  import '@/style/transition.scss'
  const appStore = useAppStore()
  const { config, isDark, device } = storeToRefs(appStore)

  defineOptions({
    name: 'GvaLayout'
  })

  useResponsive(true)
  const menuOpen = ref(false)
  const restoreMenuFocus = () => {
    document.getElementById('mobile-menu-trigger')?.focus()
  }
  watch(device, value => {
    if (value !== 'mobile') menuOpen.value = false
  })
  const font = reactive({
    color: 'rgba(0, 0, 0, .15)'
  })

  watchEffect(() => {
    font.color = isDark.value ? 'rgba(255,255,255, .15)' : 'rgba(0, 0, 0, .15)'
  })

  const router = useRouter()
  const route = useRoute()
  const routerStore = useRouterStore()

  onMounted(() => {
    // 挂载一些通用的事件
    emitter.on('reload', reload)
    if (userStore.loadingInstance) {
      userStore.loadingInstance.close()
    }
  })

  const userStore = useUserStore()
  const cacheOwner = computed(() => `${accountIdentity(userStore.userInfo)}:${Boolean(userStore.token)}`)
  const routePages = createRoutePages()
  const pages = routePages.pages
  const cachedPageNames = computed(() => [...pages.values()].map(page => page.name))
  const routePage = routePages.get
  const removeMigrationHook = installRoutePageMigration(router, routePages)
  watch(() => routerStore.cachedTabs, tabs => {
    const retained = new Set(tabs.map(routeTabKey))
    retained.add(routeTabKey(route))
    for (const key of pages.keys()) {
      if (!retained.has(key)) pages.delete(key)
    }
  })
  watch(cacheOwner, () => pages.clear(), { flush: 'sync' })
  const evictClosedTabs = keys => { for (const key of keys) pages.delete(key) }
  emitter.on('tabsClosed', evictClosedTabs)
  onUnmounted(() => {
    emitter.off('reload', reload)
    removeMigrationHook()
    emitter.off('tabsClosed', evictClosedTabs)
    if (reloadTimer) window.clearTimeout(reloadTimer)
  })

  const reloadFlag = ref(true)
  let reloadTimer = null
  const reload = async () => {
    if (reloadTimer) {
      window.clearTimeout(reloadTimer)
    }
    reloadTimer = window.setTimeout(async () => {
      if (route.meta.keepAlive) {
        reloadFlag.value = false
        await nextTick()
        reloadFlag.value = true
      } else {
        const title = route.meta.title
        router.push({ name: 'Reload', params: { title } })
      }
    }, 400)
  }
</script>

<style scoped lang="scss">
  .shell-container--mobile {
    padding-top: calc(4rem + env(safe-area-inset-top));
  }

  .shell-container--mobile .shell-content {
    height: 100%;
    padding-bottom: env(safe-area-inset-bottom);
  }

  .mobile-navigation {
    height: calc(100% - 52px);
  }
</style>
