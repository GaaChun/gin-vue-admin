<template>
  <div class="mx-2 flex items-center gap-2 lg:mx-4 lg:gap-4">

    <el-tooltip effect="dark" content="搜索" placement="bottom">
      <button type="button" class="header-tool" aria-label="搜索" @click="handleCommand">
        <el-icon><Search /></el-icon>
      </button>
    </el-tooltip>
    <el-tooltip effect="dark" content="系统设置" placement="bottom">
      <button type="button" class="header-tool" aria-label="系统设置" @click="toggleSetting">
        <el-icon><Setting /></el-icon>
      </button>
    </el-tooltip>
    <el-tooltip effect="dark" content="刷新" placement="bottom">
      <button type="button" class="header-tool" aria-label="刷新" @click="toggleRefresh">
        <el-icon :class="showRefreshAnmite ? 'animate-spin' : ''"><Refresh /></el-icon>
      </button>
    </el-tooltip>
    <el-tooltip effect="dark" content="切换主题" placement="bottom">
      <button type="button" class="header-tool" aria-label="切换主题" @click="appStore.toggleTheme(!appStore.isDark)">
        <el-icon><Sunny v-if="appStore.isDark" /><Moon v-else /></el-icon>
      </button>
    </el-tooltip>

    <gva-setting v-model:drawer="showSettingDrawer"></gva-setting>
    <command-menu ref="command" />
  </div>
</template>

<script setup>
  import { useAppStore } from '@/pinia'
  import GvaSetting from '@/view/layout/setting/index.vue'
  import { ref, onUnmounted } from 'vue'
  import { emitter } from '@/utils/bus.js'
  import CommandMenu from '@/components/commandMenu/index.vue'

  const appStore = useAppStore()
  const showSettingDrawer = ref(false)
  const showRefreshAnmite = ref(false)
  const toggleRefresh = () => {
    showRefreshAnmite.value = true
    emitter.emit('reload')
    setTimeout(() => {
      showRefreshAnmite.value = false
    }, 1000)
  }

  const toggleSetting = () => {
    showSettingDrawer.value = true
  }

  const command = ref()

  const handleCommand = () => {
    command.value.open()
  }
  const handleKeyDown = (e) => {
    if (e.ctrlKey && e.key === 'k') {
      e.preventDefault()
      handleCommand()
    }
  }
  window.addEventListener('keydown', handleKeyDown)
  onUnmounted(() => window.removeEventListener('keydown', handleKeyDown))

</script>

<style scoped lang="scss">
  .header-tool {
    width: 32px;
    height: 32px;
    display: flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--el-border-color);
    border-radius: 50%;
    box-shadow: var(--el-box-shadow-light);
  }

  @media (max-width: 991px) {
    .header-tool {
      width: var(--gva-mobile-button-height);
      height: var(--gva-mobile-button-height);
      appearance: none;
      background: transparent;
      color: inherit;
      box-shadow: none;
    }
  }
</style>
