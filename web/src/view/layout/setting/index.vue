<template>
  <el-drawer
    v-model="drawer"
    title="系统配置"
    direction="rtl"
    :size="width"
    :show-close="false"
    class="gva-theme-drawer"
  >
    <template #header="{ titleId, titleClass }">
      <div class="system-setting-heading flex items-center justify-between w-full px-6 py-4 bg-white dark:bg-gray-900 border-b border-gray-200 dark:border-gray-700">
        <el-button
          v-if="device === 'mobile'"
          class="system-setting-icon"
          :icon="ArrowLeft"
          aria-label="返回"
          title="返回"
          text
          @click="drawer = false"
        />
        <h2 :id="titleId" :class="titleClass" class="text-xl font-semibold gva-theme-text-main gva-theme-font">系统配置</h2>
        <el-button
          v-if="device === 'mobile'"
          class="system-setting-icon"
          :icon="RefreshLeft"
          aria-label="重置配置"
          title="重置配置"
          text
          @click="resetConfig"
        />
        <el-button
          v-else
          type="primary"
          size="small"
          class="reset-btn"
          :style="{ backgroundColor: config.primaryColor, borderColor: config.primaryColor }"
          @click="resetConfig"
        >
          重置配置
        </el-button>
      </div>
    </template>

    <div class="system-setting-content bg-white dark:bg-gray-900 px-6">
      <div class="system-setting-tab-strip px-8 pt-4 pb-6">
        <div class="flex justify-center">
          <div class="system-setting-tab-group inline-flex bg-gray-100 dark:bg-gray-800 rounded-xl p-1.5 border border-gray-200 dark:border-gray-700 shadow-sm">
            <button
              type="button"
              v-for="tab in tabs"
              :key="tab.key"
              :aria-pressed="activeTab === tab.key"
              :aria-label="tab.label"
              :title="tab.label"
              class="system-setting-tab border-0 bg-transparent px-4 py-2 text-base text-center cursor-pointer font-medium rounded-lg transition-all duration-150 ease-in-out min-w-[80px]"
              :class="[
                activeTab === tab.key
                  ? 'text-white shadow-md transform -translate-y-0.5'
                  : 'text-gray-600 dark:text-gray-400 hover:text-gray-900 dark:hover:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700'
              ]"
              :style="activeTab === tab.key ? { backgroundColor: config.primaryColor } : {}"
              @click="activeTab = tab.key"
            >
              <el-icon v-if="device === 'mobile'" aria-hidden="true"><component :is="tab.icon" /></el-icon>
              <template v-else>{{ tab.label }}</template>
            </button>
          </div>
        </div>
      </div>

      <div class="pb-8 h-full overflow-y-auto">
        <div class="transition-all duration-300 ease-in-out">
          <AppearanceSettings v-if="activeTab === 'appearance'" />
          <LayoutSettings v-else-if="activeTab === 'layout'" />
          <GeneralSettings v-else-if="activeTab === 'general'" />
        </div>
      </div>
    </div>
  </el-drawer>
</template>

<script setup>
  import { ref, computed, watch } from 'vue'
  import { storeToRefs } from 'pinia'
  import { ElMessage } from 'element-plus'
  import { ArrowLeft, Brush, Grid, RefreshLeft, Setting } from '@element-plus/icons-vue'
  import { useAppStore } from '@/pinia'
  import { setSelfSetting } from '@/api/user'
  import AppearanceSettings from './modules/appearance/index.vue'
  import LayoutSettings from './modules/layout/index.vue'
  import GeneralSettings from './modules/general/index.vue'

  defineOptions({
    name: 'GvaSetting'
  })

  const appStore = useAppStore()
  const { config, device } = storeToRefs(appStore)

  const activeTab = ref('appearance')

  const tabs = [
    { key: 'appearance', label: '外观', icon: Brush },
    { key: 'layout', label: '布局', icon: Grid },
    { key: 'general', label: '通用', icon: Setting }
  ]

  const width = computed(() => {
    return device.value === 'mobile' ? '100%' : '500px'
  })

  const drawer = defineModel('drawer', {
    default: true,
    type: Boolean
  })

  let saving = false
  let pending = false
  const saveConfig = async () => {
    pending = true
    if (saving) return
    saving = true
    try {
      while (pending) {
        pending = false
        const settings = { ...config.value }
        try {
          const res = await setSelfSetting(settings)
          if (res.code !== 0) throw new Error(res.msg || '保存失败')
          localStorage.setItem('originSetting', JSON.stringify(settings))
          if (!pending) ElMessage.success('保存成功')
        } catch (error) {
          if (!pending) ElMessage.error(error?.message || '保存失败，请重新调整设置重试')
        }
      }
    } finally {
      saving = false
    }
  }

  const resetConfig = () => {
    appStore.resetConfig()
  }

  watch(config, saveConfig, { deep: true })
</script>

<style lang="scss">
.gva-theme-drawer {
  .el-drawer {
    @apply bg-white dark:bg-gray-900;
  }

  .el-drawer__header {
    @apply p-0 border-0;
  }

  .el-drawer__body {
    @apply p-0;
  }

  @media (max-width: 991px) {
    .el-drawer__header { padding-block: 0 !important; }
    .system-setting-heading { gap: 8px; padding: 6px 12px; }
    .system-setting-heading h2 { flex: 1; margin: 0; font-size: 16px; }
    .system-setting-heading .system-setting-icon { margin-left: 0; padding: 0; font-size: 16px; }
    .system-setting-content { padding-inline: 12px; }
    .system-setting-tab-strip { padding: 8px 0 12px; }
    .system-setting-tab-group { gap: 8px; }
    .system-setting-tab {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      min-width: var(--gva-mobile-button-height);
      min-height: var(--gva-mobile-button-height);
      padding: 0;
      font-size: 16px;
    }
  }
}

.gva-theme-font {
  font-family: 'Inter', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
}

.gva-theme-card-bg {
  @apply bg-gray-50 dark:bg-gray-800 border border-gray-200 dark:border-gray-700 rounded-xl p-4 shadow-sm;
}

.gva-theme-card-white {
  @apply bg-white dark:bg-gray-700 border border-gray-200 dark:border-gray-600 rounded-lg p-5 hover:shadow-md transition-all duration-150 ease-in-out hover:-translate-y-0.5;
}

.gva-theme-section-header {
  @apply flex items-center justify-center mb-6;
}

.gva-theme-section-title {
  @apply px-6 text-lg font-semibold text-gray-700 dark:text-gray-300;
}

.gva-theme-divider {
  @apply h-px bg-gray-200 dark:bg-gray-700 flex-1;
}

.gva-theme-text-main {
  @apply text-gray-900 dark:text-white;
}

.gva-theme-text-sub {
  @apply text-gray-600 dark:text-gray-400;
}

.gva-theme-section-content {
  animation: fadeInUp 0.3s ease;
}

.gva-theme-setting-item {
  @apply flex items-center justify-between py-4 gva-theme-font border-b border-gray-100 dark:border-gray-700 last:border-b-0;
}

.gva-theme-setting-label {
  @apply text-sm font-medium gva-theme-text-main;
}

.gva-theme-mode-selector {
  @apply inline-flex bg-gray-100 dark:bg-gray-800 border border-gray-200 dark:border-gray-700 rounded-lg p-1 gap-1;
}

.gva-theme-mode-item {
  @apply flex flex-col items-center justify-center px-3 py-2 rounded-md cursor-pointer transition-all duration-150 ease-in-out min-w-[64px];
}

.gva-theme-layout-card {
  @apply bg-white dark:bg-gray-700 border-2 border-gray-200 dark:border-gray-600 rounded-xl p-3 cursor-pointer transition-all duration-150 ease-in-out hover:-translate-y-1 hover:shadow-xl;
}

@keyframes fadeInUp {
  from {
    opacity: 0;
    transform: translateY(12px);
  }

  to {
    opacity: 1;
    transform: translateY(0);
  }
}

/* Custom scrollbar for webkit browsers */
.gva-theme-drawer ::-webkit-scrollbar {
  width: 6px;
}

.gva-theme-drawer ::-webkit-scrollbar-track {
  background: #f3f4f6;
  border-radius: 3px;
}

.gva-theme-drawer ::-webkit-scrollbar-thumb {
  background: #d1d5db;
  border-radius: 3px;

  &:hover {
    background: #9ca3af;
  }
}

.dark .gva-theme-drawer ::-webkit-scrollbar-track {
  background: #1f2937;
}

.dark .gva-theme-drawer ::-webkit-scrollbar-thumb {
  background: #4b5563;

  &:hover {
    background: #6b7280;
  }
}
</style>

<style lang="scss" scoped>
.reset-btn {
  @apply rounded-lg font-medium transition-all duration-150 ease-in-out hover:-translate-y-0.5 hover:brightness-90 hover:shadow-lg;
}
</style>
