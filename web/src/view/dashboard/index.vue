<template>
  <main class="h-full overflow-auto bg-slate-50/60 p-4 dark:bg-slate-900 lg:p-6">
    <header class="mb-5">
      <p class="text-xs tracking-[0.2em] text-slate-500 dark:text-slate-400">WAREHOUSE · DELIVERY</p>
      <h1 class="mt-2 text-2xl font-semibold text-slate-900 dark:text-white">送货单工作台</h1>
      <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">送货单状态、录入量与客户金额</p>
    </header>

    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="mb-4" />
    <section class="mb-6">
      <h2 class="mb-3 text-base font-semibold text-slate-900 dark:text-white">最近访问</h2>
      <div v-if="recentVisits.length" class="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6">
        <button
          v-for="item in recentVisits"
          :key="item.id"
          type="button"
          class="min-h-11 min-w-0 break-words rounded-lg border border-slate-100 bg-white px-3 py-3 text-left text-sm text-slate-700 hover:border-[var(--el-color-primary)] hover:text-[var(--el-color-primary)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--el-color-primary)] sm:truncate dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200"
          @click="openRecentMenu(item)"
        >{{ item.title }}</button>
      </div>
      <el-empty v-else :description="recentVisitError || '暂无可访问的菜单'" :image-size="72" />
    </section>
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <el-card v-for="item in cards" :key="item.key" shadow="hover" class="!rounded-xl">
        <div class="flex items-center justify-between gap-3">
          <div>
            <p class="text-sm text-slate-500 dark:text-slate-400">{{ item.label }}</p>
            <strong class="mt-2 block text-3xl font-semibold text-slate-900 dark:text-white">{{ loading ? '—' : (stats[item.key]?.toLocaleString() ?? '—') }}</strong>
            <span class="mt-1 block text-xs text-slate-400">{{ item.caption }}</span>
          </div>
          <div class="flex h-12 w-12 items-center justify-center rounded-xl" :class="item.color">
            <el-icon :size="24"><component :is="item.icon" /></el-icon>
          </div>
        </div>
      </el-card>
    </div>
    <section class="mt-6 grid grid-cols-1 gap-4 xl:grid-cols-2">
      <el-card shadow="never" class="!rounded-xl">
        <h2 class="font-semibold">每日送货单录入量（{{ dashboard?.month || '当月' }}）</h2>
        <!-- <p class="mt-1 text-xs text-slate-500">按创建时间和录入人统计，包含所有状态，排除已删除单据</p> -->
        <el-alert v-if="chartError" :title="chartError" type="error" :closable="false" class="mt-4" />
        <el-skeleton v-else-if="chartLoading" :rows="5" animated />
        <el-empty v-else-if="!dashboard?.dailyEntries?.length" description="当月暂无录入数据" />
        <template v-else>
          <ul class="mt-4 space-y-3 md:hidden" aria-label="每日送货单录入量明细">
            <li v-for="(entry, index) in dashboard.dailyEntries" :key="index" class="rounded-lg bg-slate-50 p-3 text-sm dark:bg-slate-800">
              <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
                <span class="min-w-0 break-all">{{ entry.userName || '未知用户' }}</span>
                <strong class="ml-auto text-right">{{ entry.count }} 单</strong>
              </div>
              <div class="mt-1 text-slate-500 dark:text-slate-400">{{ entry.date }}</div>
            </li>
          </ul>
          <VChart class="hidden md:block" :option="dailyOption" autoresize style="height: 360px" />
        </template>
      </el-card>
      <el-card shadow="never" class="!rounded-xl">
        <h2 class="font-semibold">客户当月送货金额（{{ dashboard?.month || '当月' }}）</h2>
        <!-- <p class="mt-1 text-xs text-slate-500">按送货日期和客户统计单据合计，包含所有状态，排除已删除单据</p> -->
        <el-alert v-if="chartError" :title="chartError" type="error" :closable="false" class="mt-4" />
        <el-skeleton v-else-if="chartLoading" :rows="5" animated />
        <el-empty v-else-if="!dashboard?.customerAmounts?.length" description="当月暂无送货金额数据" />
        <template v-else>
          <ul class="mt-4 space-y-3 md:hidden" aria-label="客户当月送货金额明细">
            <li v-for="(row, index) in dashboard.customerAmounts" :key="index" class="rounded-lg bg-slate-50 p-3 text-sm dark:bg-slate-800">
              <div class="break-all">{{ row.customerName || '未知客户' }}</div>
              <div class="mt-1 break-all text-right font-semibold">¥ {{ row.amount }} 元</div>
            </li>
          </ul>
          <VChart class="hidden md:block" :option="customerOption" autoresize :style="{ height: `${Math.max(360, dashboard.customerAmounts.length * 32 + 80)}px` }" />
        </template>
      </el-card>
    </section>
  </main>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import 'echarts'
import VChart from 'vue-echarts'
import { useRouter } from 'vue-router'
import { useRouterStore } from '@/pinia/modules/router'
import { CircleCheck, Clock, Document, Calendar } from '@element-plus/icons-vue'
import { getRecentMenuVisits } from '@/api/menu'
import { getDeliveryDashboard, listDeliveryNotes } from '@/plugin/warehouse/api/delivery-dashboard'
import { defaultMenuEntries, sortRecentVisits } from './recentVisits'
import { emitter } from '@/utils/bus'

const router = useRouter()
const routerStore = useRouterStore()

const cards = [
  { key: 'total', label: '送货单总数', caption: '全部状态', icon: Document, color: 'bg-blue-50 text-blue-600 dark:bg-blue-400/10' },
  { key: 'draft', label: '待审核', caption: '草稿单据', icon: Clock, color: 'bg-amber-50 text-amber-600 dark:bg-amber-400/10' },
  { key: 'reviewed', label: '已审核', caption: '已完成审核', icon: CircleCheck, color: 'bg-emerald-50 text-emerald-600 dark:bg-emerald-400/10' },
  { key: 'month', label: '本月送货单', caption: '按送货时间统计', icon: Calendar, color: 'bg-violet-50 text-violet-600 dark:bg-violet-400/10' }
]
const stats = reactive({ total: null, draft: null, reviewed: null, month: null })
const loading = ref(false)
const error = ref('')
const recentVisits = ref([])
const recentVisitError = ref('')
const dashboard = ref(null)
const chartLoading = ref(false)
const chartError = ref('')
const dailyOption = computed(() => {
  const [year, month] = dashboard.value.month.split('-').map(Number)
  const days = Array.from({ length: new Date(Date.UTC(year, month, 0)).getUTCDate() }, (_, i) => `${dashboard.value.month}-${String(i + 1).padStart(2, '0')}`)
  const users = new Map()
  for (const entry of dashboard.value.dailyEntries) {
    if (!users.has(entry.userId)) users.set(entry.userId, { name: entry.userName || '未知用户', values: new Map() })
    users.get(entry.userId).values.set(entry.date, entry.count)
  }
  return {
    tooltip: { trigger: 'axis' }, legend: { type: 'scroll', bottom: 0 },
    grid: { left: 48, right: 20, top: 25, bottom: 70 },
    xAxis: { type: 'category', data: days }, yAxis: { type: 'value', minInterval: 1, name: '单' },
    series: [...users.values()].map(user => ({ name: user.name, type: 'line', data: days.map(day => user.values.get(day) || 0) }))
  }
})
const customerOption = computed(() => {
  const rows = dashboard.value.customerAmounts
  return {
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
    grid: { left: 150, right: 32, top: 20, bottom: 35 },
    xAxis: { type: 'value', name: '元' },
    yAxis: { type: 'category', inverse: true, data: rows.map(row => row.customerName || '未知客户'), axisLabel: { width: 130, overflow: 'truncate' } },
    series: [{ type: 'bar', data: rows.map(row => Number(row.amount)) }]
  }
})

async function loadDashboard() {
  chartLoading.value = true
  chartError.value = ''
  try {
    dashboard.value = await getDeliveryDashboard()
  } catch (e) {
    dashboard.value = null
    chartError.value = e.message || '图表统计加载失败'
  } finally {
    chartLoading.value = false
  }
}


async function loadRecentVisits() {
  recentVisitError.value = ''
  const routeMap = routerStore.routeMap
  try {
    const res = await getRecentMenuVisits()
    if (res.code !== 0 || !Array.isArray(res.data)) throw new Error('响应格式无效')
    const visits = res.data
      .filter((item) => {
        const menu = routeMap[item.name]
        return menu && !menu.hidden
      })
      .map((item) => ({
        id: item.menuId,
        name: item.name,
        title: item.title,
        visitCount: item.visitCount,
        lastVisitedAt: item.lastVisitedAt
      }))
    recentVisits.value = visits.length
      ? sortRecentVisits(visits)
      : defaultMenuEntries(routerStore.asyncRouters?.[0]?.children)
  } catch {
    recentVisits.value = []
    recentVisitError.value = '最近访问暂不可用'
  }
}
function openRecentMenu(item) {
  const query = {}
  const params = {}
  routerStore.routeMap[item.name]?.parameters?.forEach((parameter) => {
    if (parameter.type === 'query') {
      query[parameter.key] = parameter.value
    } else {
      params[parameter.key] = parameter.value
    }
  })
  router.push({ name: item.name, query, params })
}

async function loadStats() {
  loading.value = true
  error.value = ''
  const now = new Date()
  const parts = new Intl.DateTimeFormat('en-US', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit' }).formatToParts(now)
  const year = Number(parts.find(part => part.type === 'year').value)
  const monthNumber = Number(parts.find(part => part.type === 'month').value)
  const monthStart = `${new Date(Date.UTC(year, monthNumber - 1, 1)).toISOString().slice(0, 10)}T00:00:00+08:00`
  const nextMonth = `${new Date(Date.UTC(year, monthNumber, 1)).toISOString().slice(0, 10)}T00:00:00+08:00`
  try {
    const [all, drafts, reviewed, month] = await Promise.all([
      listDeliveryNotes({ page: 1, pageSize: 1 }),
      listDeliveryNotes({ page: 1, pageSize: 1, status: 'draft' }),
      listDeliveryNotes({ page: 1, pageSize: 1, status: 'reviewed' }),
      listDeliveryNotes({ page: 1, pageSize: 1, deliveredFrom: monthStart, deliveredTo: nextMonth })
    ])
    stats.total = all.total
    stats.draft = drafts.total
    stats.reviewed = reviewed.total
    stats.month = month.total
  } catch (e) {
    error.value = e.message || '送货单统计加载失败'
  } finally {
    loading.value = false
  }
}

function refreshRecentVisits() {
  loadRecentVisits()
}

onMounted(() => {
  emitter.on('recent-visits-updated', refreshRecentVisits)
  loadStats()
  loadDashboard()
  loadRecentVisits()
})
onBeforeUnmount(() => emitter.off('recent-visits-updated', refreshRecentVisits))
defineOptions({ name: 'Dashboard' })
</script>
