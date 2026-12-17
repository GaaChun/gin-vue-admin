<template>
  <div v-if="photoId" class="ocr-page">
    <el-result v-if="deleted" icon="info" title="这张图片已删除">
      <template #extra><el-button @click="backToList">返回列表</el-button></template>
    </el-result>
    <OcrEditor v-else-if="current" :photo="current" @back="backToList" />
    <el-result v-else-if="failed" icon="warning" title="图片读取失败">
      <template #extra><el-button @click="backToList">返回列表</el-button><el-button type="primary" @click="loadPhoto">重试</el-button></template>
    </el-result>
    <el-skeleton v-else animated :rows="8" />
  </div>
  <div v-else class="py-2">
    <div class="gva-search-box tools">
      <el-input v-model="keyword" clearable placeholder="按图片名称搜索" @clear="search" @keyup.enter="search" />
      <el-button @click="search">查询</el-button>
      <el-button v-if="canUpload" type="primary" icon="Upload" @click="picker.click()">批量上传图片</el-button>
      <el-button v-if="canDelete" type="danger" plain :loading="deleting" :disabled="!chosen.length" @click="removePhotos(chosen)">批量删除 ({{ chosen.length }})</el-button>
      <input ref="picker" type="file" accept="image/jpeg,image/png,image/webp" multiple hidden @change="queue">
      <el-button v-if="canExport" :disabled="!exportIds.length || downloading" @click="downloadZip(exportIds)">导出所选 ({{ exportIds.length }})</el-button>
      <el-button v-if="canExport" icon="Download" :loading="downloading" @click="downloadZip()">导出全部已标注</el-button>
    </div>
    <div class="gva-table-box">
      <el-table v-if="!mobile" :data="rows" row-key="ID" @selection-change="items => selected = items.map(idOf)">
        <el-table-column v-if="canExport || canDelete" type="selection" :selectable="row => canDelete || row.count > 0" width="46" />
        <el-table-column prop="name" label="图片名称" min-width="210" show-overflow-tooltip />
        <el-table-column label="尺寸 / 大小" min-width="186"><template #default="{ row }">{{ info(row) }}</template></el-table-column>
        <el-table-column label="标注进度" width="115"><template #default="{ row }">{{ progress(row) }}</template></el-table-column>
        <el-table-column label="创建人" width="110" show-overflow-tooltip><template #default="{ row }">{{ actor(row, 'created') }}</template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatTimeToStr(row.CreatedAt) }}</template></el-table-column>
        <el-table-column label="修改人" width="110" show-overflow-tooltip><template #default="{ row }">{{ actor(row, 'updated') }}</template></el-table-column>
        <el-table-column label="修改时间" width="180"><template #default="{ row }">{{ formatTimeToStr(row.UpdatedAt) }}</template></el-table-column>
        <el-table-column label="操作" fixed="right" width="182">
          <template #default="{ row }">
            <el-button link type="primary" @click="open(row)">标注</el-button>
            <el-button link :disabled="!row.count" @click="preview(row)">预览</el-button>
            <el-button v-if="canDelete" link type="danger" :disabled="deleting" @click="removePhotos([row])">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <template v-else>
        <el-empty v-if="!rows.length" description="上传送货单，开始标注" />
        <article v-for="row in rows" :key="row.ID">
          <el-checkbox-group v-if="canDelete || canExport" v-model="selected">
            <el-checkbox :value="row.ID" :disabled="!canDelete && !row.count">{{ row.name }}</el-checkbox>
          </el-checkbox-group>
          <strong v-else>{{ row.name }}</strong>
          <p>{{ info(row) }} · {{ progress(row) }}</p>
          <p>创建人 {{ actor(row, 'created') }} · {{ formatTimeToStr(row.CreatedAt) }}</p>
          <p>修改人 {{ actor(row, 'updated') }} · {{ formatTimeToStr(row.UpdatedAt) }}</p>
          <el-button v-if="canDelete" type="danger" plain :disabled="deleting" @click="removePhotos([row])">删除</el-button>
          <el-button type="primary" @click="open(row)">标注</el-button>
          <el-button :disabled="!row.count" @click="preview(row)">预览</el-button>
        </article>
      </template>
      <el-pagination v-model:current-page="page" :page-size="20" :total="total" :layout="mobile ? 'prev,pager,next' : 'total,prev,pager,next'" :pager-count="5" @current-change="load" />
      <p class="hint">全量导出包含所有分页的已标注图片，不受搜索条件限制。每次生成一个 ZIP，含整图、W3C 标注、送货单绑定、切图和 rec_gt.txt。</p>
    </div>
    <el-dialog v-model="uploading" title="批量上传图片" :width="mobile ? '96%' : '620px'" :show-close="!busy" :close-on-click-modal="false" :close-on-press-escape="!busy" @closed="clearQueue">
      <p>按当前方向压缩上传，长边最多 2560 像素，每张不超过 2 MiB。</p>
      <div class="tools">
        <el-button :disabled="busy" @click="picker.click()">追加图片</el-button>
        <span>共 {{ files.length }} 张 · 成功 {{ completed }} 张 · 失败 {{ failures }} 张</span>
      </div>
      <el-progress v-if="files.length" :percentage="Math.round((completed + failures) * 100 / files.length)" :status="failures ? 'exception' : undefined" />
      <div class="queue">
        <div v-for="item in files" :key="item.url" class="upload-item">
          <img loading="lazy" :src="item.url" :style="{ transform: 'rotate(' + item.turns * 90 + 'deg)' }">
          <span>{{ item.file.name }}<br><small :class="{ error: item.failed }">{{ item.status || '等待上传' }}</small></span>
          <el-button :disabled="busy || item.done" @click="item.turns = (item.turns + 3) % 4">左转 90°</el-button>
          <el-button v-if="!item.done" link type="danger" :disabled="busy" @click="discard(item)">移除</el-button>
        </div>
      </div>
      <template #footer><el-button :disabled="busy" @click="uploading = false">关闭</el-button><el-button type="primary" :loading="busy" @click="submit" :disabled="files.length === completed">{{ failures && failures + completed === files.length ? '重试失败项' : '压缩并上传' }}</el-button></template>
    </el-dialog>
    <el-image-viewer v-if="previewURL" :url-list="[previewURL]" @close="closePreview" />
  </div>
</template>

<script setup>
import { computed, ref, onMounted, onActivated, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMediaQuery } from '@vueuse/core'
import { ElMessage, ElMessageBox } from 'element-plus'
import { emitter } from '@/utils/bus'
import { prepareTabClose } from '@/utils/tab-close'
import { useRouterStore } from '@/pinia/modules/router'
import { formatTimeToStr } from '@/utils/date'
import { idOf, showError } from '../api/common'
import { deletePhotos, listPhotos, readPhoto, photoURL, uploadPhoto, exportDataset } from '../api/ocr'
import { compressPhoto } from '../ocr-image'
import OcrEditor from '../components/ocr-editor.vue'

defineOptions({ name: 'OcrAnnotation' })
const mobile = useMediaQuery('(max-width: 767px)')
const page = ref(1)
const keyword = ref('')
const total = ref(0)
const rows = ref([])
const selected = ref([])
const chosen = computed(() => rows.value.filter(row => selected.value.includes(idOf(row))))
const exportIds = computed(() => chosen.value.filter(row => row.count > 0).map(idOf))
const canDelete = ref(false)
const canUpload = ref(false)
const deleting = ref(false)
const actor = (row, action) => row[action + 'ByName'] || (row[action + 'By'] ? '#' + row[action + 'By'] : '—')
const picker = ref()
const files = ref([])
const completed = computed(() => files.value.filter(item => item.done).length)
const failures = computed(() => files.value.filter(item => item.failed).length)
const uploading = ref(false)
const busy = ref(false)
const tabs = useRouterStore()
const deleted = ref(false)
const route = useRoute()
const router = useRouter()
// The layout supplies a separate route snapshot for each cached tab.
const photoId = route.query.ocrPhoto
const current = ref(null)
const failed = ref(false)
const previewURL = ref('')
const info = row => row.width + ' × ' + row.height + ' / ' + Math.ceil(row.size / 1024) + ' KiB'
const progress = row => row.count ? row.count + ' 个框' : '待标注'
const canExport = ref(false)
const downloading = ref(false)
async function downloadZip(ids) {
  if (downloading.value) return
  downloading.value = true
  try { await exportDataset(ids) } catch (error) {
    if (error.name !== 'AbortError') showError(error)
  } finally { downloading.value = false }
}
let requestId = 0
async function load() {
  const token = ++requestId
  try {
    const data = await listPhotos({ page: page.value, pageSize: 20, keyword: keyword.value.trim() })
    if (token !== requestId) return
    canExport.value = data.canExport
    canDelete.value = data.canDelete
    canUpload.value = data.canUpload
    rows.value = data.list || []
    selected.value = []
    total.value = data.total
  } catch (e) { showError(e) }
}
async function removePhotos(items) {
  if (deleting.value || !items.length) return
  const targets = [...items]
  const label = targets.length === 1 ? '「' + targets[0].name + '」' : '选中的 ' + targets.length + ' 张图片'
  const count = targets.reduce((n, item) => n + item.count, 0)
  deleting.value = true
  try {
    await ElMessageBox.confirm('删除' + label + '及其 ' + count + ' 个标注框？删除后将从列表和训练集导出中移除，原送货单不受影响。', '确认删除', {
      type: 'warning', confirmButtonText: '确认删除', cancelButtonText: '取消'
    })
    const ids = new Set(targets.map(idOf))
    const editors = tabs.cachedTabs.filter(tab => tab.name === route.name && ids.has(Number(tab.query.ocrPhoto)))
    if (!(await prepareTabClose(editors))) return
    await deletePhotos(targets)
    emitter.emit('ocrPhotosDeleted', ids)
    ElMessage.success('已删除 ' + targets.length + ' 张图片')
    if (page.value > 1 && targets.length === rows.value.length) page.value--
    await load()
  } catch (error) {
    showError(error)
    if (error?.business) await load()
  } finally { deleting.value = false }
}
function search() {
  page.value = 1
  return load()
}
function queue(event) {
  if (busy.value) return
  for (const file of event.target.files) {
    files.value.push({ file, url: URL.createObjectURL(file), turns: 0 })
  }
  event.target.value = ''
  uploading.value = !!files.value.length
}
function discard(item) {
  URL.revokeObjectURL(item.url)
  files.value.splice(files.value.indexOf(item), 1)
  if (!files.value.length) uploading.value = false
}
function clearQueue() {
  files.value.forEach(item => URL.revokeObjectURL(item.url))
  files.value = []
}
async function submit() {
  if (busy.value) return
  busy.value = true
  for (const item of files.value) { if (!item.done) item.failed = false }
  for (const item of files.value) {
    if (item.done) continue
    try {
      item.status = '压缩上传中…'
      const photo = await uploadPhoto(await compressPhoto(item.file, item.turns))
      item.status = '已上传 · ' + info(photo)
      item.done = true
    } catch (error) { item.failed = true; item.status = error.message || '上传失败' }
  }
  busy.value = false
  keyword.value = ''
  if (files.value.every(item => item.done)) {
    uploading.value = false
    ElMessage.success('已上传 ' + completed.value + ' 张图片')
  }
  await search()
}
function open(row) {
  return router.push({ name: route.name, query: { ...route.query, ocrPhoto: String(idOf(row)) } })
}
function backToList() {
  const query = { ...route.query }
  delete query.ocrPhoto
  return router.push({ name: route.name, query })
}
async function loadPhoto() {
  failed.value = false
  try { current.value = await readPhoto(photoId) } catch (e) {
    failed.value = true
    showError(e)
  }
}
async function preview(row) {
  try { previewURL.value = await photoURL(idOf(row), true) } catch (e) { showError(e) }
}
function closePreview() {
  URL.revokeObjectURL(previewURL.value)
  previewURL.value = ''
}
let activated = false
function markDeleted(ids) {
  if (ids.has(Number(photoId))) deleted.value = true
}
onMounted(() => {
  if (photoId) {
    emitter.on('ocrPhotosDeleted', markDeleted)
    loadPhoto()
  } else load()
})
onActivated(() => {
  if (activated && !photoId) load()
  activated = true
})
onBeforeUnmount(() => {
  emitter.off('ocrPhotosDeleted', markDeleted)
  clearQueue()
  closePreview()
})
</script>

<style scoped>
.tools, .upload-item { display:flex; align-items:center; flex-wrap:wrap; gap:12px }
.tools .el-input { width: min(230px, 100%) }
.tools .el-button { margin:0 }
.error { color:var(--el-color-danger) }
.el-progress { margin:12px 0 }
.queue { max-height:50vh; overflow:auto }
.upload-item, article { padding:12px 0; border-bottom:1px solid var(--el-border-color-lighter); overflow-wrap:anywhere }
.upload-item img { width:100px; height:100px; object-fit:contain }
.upload-item span { flex:1; min-width:80px }
.el-pagination, .hint { margin-top:16px }
.hint { color:var(--el-text-color-secondary); line-height:1.6; font-size:13px }
@media(max-width:767px){ .el-button {min-height:44px} article :deep(.el-checkbox__label){white-space:normal} }
</style>
