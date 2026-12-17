<template>
  <div class="ocr-editor" @keydown.ctrl.s.prevent="save">
    <header class="actions">
      <el-button @click="back">返回列表</el-button>
      <strong :title="photo.name">{{ photo.name }}</strong>
      <el-button v-if="failed" type="warning" @click="start">重新加载图片</el-button>
      <span>{{ boxes.length }} 个框{{ dirty ? ' · 未保存' : '' }}</span>
      <el-button type="primary" :disabled="!ready" :loading="saving" @click="save">保存标注</el-button>
    </header>
    <div class="workspace" :inert="saving || !ready || undefined">
      <section class="canvas-pane">
        <div class="actions">
          <el-button-group>
            <el-button :disabled="zoom <= 50" @click="zoom -= 25">缩小</el-button>
            <el-button @click="zoom = 100">{{ zoom }}%</el-button>
            <el-button :disabled="zoom >= 300" @click="zoom += 25">放大</el-button>
          </el-button-group>
          <el-switch v-model="drawing" active-text="画框" inactive-text="浏览" @change="value => anno?.setDrawingEnabled(value)" />
        </div>
        <div class="stage" :class="{ browsing: !drawing }">
          <div :style="{width: zoom + '%'}"><img ref="image" alt="送货单" class="sheet"></div>
        </div>
      </section>
      <aside>
        <div class="actions">
          <el-button type="primary" plain @click="findNotes">选择送货单</el-button>
          <el-button @click="pending = null; showDetails = false">手动标注</el-button>
        </div>
        <p v-if="pending" class="next">下一框 · 第 {{ pending.row + 1 }} 行 {{ fields[pending.field] }} · {{ pending.text }}</p>

        <section v-if="active" class="edit" aria-label="当前标注">
          <div class="actions">
            <strong>正在编辑 #{{ boxes.indexOf(active) + 1 }}</strong>
            <el-button type="danger" link @click="remove">删除此框 (Delete)</el-button>
            <el-button link @click="exitEdit">退出编辑 (Esc)</el-button>
          </div>
          <canvas ref="crop" aria-label="当前框局部放大图" />
          <div class="entry">
            <el-select v-model="active.field" aria-label="标注类型" @change="unbind">
              <el-option v-for="(label, key) in fields" :key="key" :value="key" :label="label" />
            </el-select>
            <el-input ref="textInput" v-model="active.text" aria-label="当前框文字" maxlength="200" placeholder="输入框内文字" @input="dirty = true" @keydown.enter="finish" />
          </div>
          <small v-if="active.detailId">送货单 #{{ active.noteId }} / 明细 #{{ active.detailId }} <el-button link @click="unbind">解绑</el-button></small>
          <div class="actions">
            <el-button v-if="pending" link type="primary" @click="bindCurrent">改绑到所选明细</el-button>
            <el-button class="finish" type="success" plain :disabled="!active.text.trim()" @click="finish">完成此框</el-button>
          </div>
        </section>
        <p v-else class="empty">在图片上拖动画框，或点击结果回到对应位置。</p>
        <el-button v-if="details.length" class="toggle" text @click="showDetails = !showDetails">{{ showDetails ? '收起' : '展开' }}送货明细</el-button>
        <div v-if="details.length && showDetails" ref="binding" class="binding">
          <strong>{{ note.number }} · {{ note.department }}</strong>
          <div class="cells">
            <span>行</span><span>名称</span><span>数量</span><span>单价</span>
            <template v-for="(detail, i) in details" :key="idOf(detail)">
              <span>{{ detail.lineNo }}</span>
              <button v-for="field in standard" :key="field" :class="{ chosen: pending?.row === i && pending?.field === field, used: bound(detail, field) }" @click="choose(i, field)">
                {{ valueOf(detail, field) }}
              </button>
            </template>
          </div>
        </div>
        <section class="results">
          <h3>标注结果 <span>{{ results.length }}</span></h3>
          <div class="labels">
            <button v-for="{ box, index } in results" :key="box.id" @click="select(box)">
              <span>#{{ index + 1 }}</span><span>{{ fields[box.field] }}</span><b>{{ box.text || '待填写' }}</b>
            </button>
            <p v-if="!results.length">暂无其他标注</p>
          </div>
        </section>
      </aside>
    </div>
    <el-dialog v-model="choosing" append-to-body title="选择历史送货单" width="min(800px, 96vw)">
      <div class="filters">
        <el-date-picker v-model="date" value-format="YYYY-MM-DD" placeholder="送货日期" />
        <el-select v-model="brandId" filterable clearable placeholder="客户">
          <el-option v-for="brand in brands" :key="idOf(brand)" :value="idOf(brand)" :label="brand.name" />
        </el-select>
        <el-input v-model="number" clearable placeholder="送货单号" @keyup.enter="lookup(1)" />
        <el-input v-model="department" clearable placeholder="部门" @keyup.enter="lookup(1)" />
        <el-button type="primary" @click="lookup(1)">查询</el-button>
      </div>
      <div class="notes">
        <button v-for="row in notes" :key="idOf(row)" @click="loadNote(row)">
          {{ row.deliveredAt.slice(0,10) }} · {{ row.brandName || row.brandNameSnapshot }} · {{ row.department }} · {{ row.number }}
        </button>
        <el-empty v-if="!notes.length" description="没有匹配的送货单" />
      </div>
      <el-pagination :current-page="page" :total="total" layout="prev,pager,next" :pager-count="5" @current-change="lookup" />
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, computed, nextTick, onBeforeUnmount, onMounted, onActivated, onDeactivated, watch } from 'vue'
import { useRoute, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { registerTabClose } from '@/utils/tab-close'
import { useAppStore } from '@/pinia'
import { ElMessage, ElMessageBox } from 'element-plus'
import { createImageAnnotator } from '@annotorious/annotorious'
import '@annotorious/annotorious/annotorious.css'
import { idOf, showError, allOptions } from '../api/common'
import { listNotes, noteDetail, photoURL, savePhoto } from '../api/ocr'
import { trimDecimal } from '../delivery-input'

const props = defineProps({ photo: { type: Object, required: true } })
const emit = defineEmits(['back'])
const app = useAppStore()
const route = useRoute()
const showDetails = ref(false)
const ready = ref(false)
const crop = ref()
const fields = { name: '名称', quantity: '数量', unitPrice: '单价', custom: '自定义' }
const standard = ['name', 'quantity', 'unitPrice']
const image = ref()
const textInput = ref()
const binding = ref()
const zoom = ref(100)
const drawing = ref(true)
const dirty = ref(false)
const saving = ref(false)
const boxes = ref([])
const activeId = ref('')
const active = computed(() => boxes.value.find(b => b.id === activeId.value))
const results = computed(() => boxes.value.map((box, index) => ({ box, index })).filter(({ box }) => box !== active.value))
const pending = ref(null)
const note = ref({})
const details = ref([])
const choosing = ref(false)
const date = ref('')
const number = ref('')
const department = ref('')
const brandId = ref()
const brands = ref([])
const notes = ref([])
const page = ref(1)
const total = ref(0)
let version = props.photo.version
let anno
let url
let disposed = false
let suspended = false
let loading = false
const failed = ref(false)

function toAnnotation({ id, x, y, width, height }) {
  const bounds = { minX: x, minY: y, maxX: x + width, maxY: y + height }
  return { id, bodies: [], target: { annotation: id, selector: { type: 'RECTANGLE', geometry: { x, y, w: width, h: height, bounds } } } }
}
function coords(annotation) {
  const { minX, minY, maxX, maxY } = annotation.target.selector.geometry.bounds
  const x = Math.max(0, Math.round(minX))
  const y = Math.max(0, Math.round(minY))
  return { x, y, width: Math.min(props.photo.width, Math.round(maxX)) - x, height: Math.min(props.photo.height, Math.round(maxY)) - y }
}
async function start() {
  if (anno || loading) return
  loading = true
  failed.value = false
  try {
    if (!url) {
      url = await photoURL(idOf(props.photo))
      if (disposed) return URL.revokeObjectURL(url)
      image.value.src = url
      await image.value.decode()
      boxes.value = (props.photo.boxes || []).map((b, i) => ({ ...b, id: 'box-' + i }))
    }
    if (disposed || suspended || !url || !image.value.naturalWidth || anno) return
    anno = createImageAnnotator(image.value, { drawingMode: 'drag', drawingEnabled: drawing.value })
    anno.setAnnotations(boxes.value.map(toAnnotation))
    highlight()
    if (active.value) anno.setSelected(activeId.value)
    ready.value = true
    anno.on('createAnnotation', annotation => {
      const box = { id: annotation.id, field: 'custom', text: '', ...coords(annotation) }
      boxes.value.push(box)
      activeId.value = box.id
      dirty.value = true
      if (pending.value) bindCurrent()
      else nextTick(() => textInput.value?.focus())
    })
    anno.on('selectionChanged', items => {
      if (items.length) activeId.value = items[0].id
    })
    anno.on('updateAnnotation', annotation => {
      const item = boxes.value.find(b => b.id === annotation.id)
      if (item) { Object.assign(item, coords(annotation)); dirty.value = true }
    })
  } catch (error) {
    if (disposed) return
    failed.value = true
    if (url) URL.revokeObjectURL(url)
    url = null
    showError(error)
  } finally { loading = false }
}
function highlight() {
  anno?.setStyle(annotation => annotation.id === activeId.value
    ? { stroke: '#13ce70', strokeWidth: 3, fill: '#13ce70', fillOpacity: 0.1 }
    : { stroke: '#ffffff', strokeWidth: 1.5, fill: '#fff', fillOpacity: 0.04 })
}
// Match the editor to the same image-space coordinates used by the export.
watch(() => {
  const b = active.value
  return b && [b.id, b.x, b.y, b.width, b.height]
}, () => {
  const b = active.value
  highlight()
  if (!b || !crop.value || b.width <= 0 || b.height <= 0) return
  const canvas = crop.value
  canvas.width = b.width
  canvas.height = b.height
  canvas.getContext('2d').drawImage(image.value, b.x, b.y, b.width, b.height, 0, 0, b.width, b.height)
}, { flush: 'post' })
function finish(event) {
  if (event?.isComposing || !active.value?.text.trim()) return
  exitEdit()
}
function handleShortcut(event) {
  if (!['Escape', 'Delete'].includes(event.key) || event.defaultPrevented || event.isComposing || event.repeat ||
    event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
  if (!ready.value || saving.value || choosing.value || !active.value || !anno) return
  const target = event.target
  if (target !== document.body && !image.value.closest('.ocr-editor').contains(target)) return
  if (target.closest?.('[aria-expanded="true"]')) return
  if (event.key === 'Delete' && (target.isContentEditable || target.closest?.('input, textarea, select, [role="textbox"]'))) return
  event.preventDefault()
  if (event.key === 'Escape') exitEdit()
  else remove()
}
function exitEdit() {
  anno.cancelSelected()
  activeId.value = ''
}
function select(box) {
  activeId.value = box.id
  anno.setSelected(box.id)
  const stage = image.value.closest('.stage')
  const scale = image.value.clientWidth / props.photo.width
  stage.scrollTo({ left: (box.x + box.width / 2) * scale - stage.clientWidth / 2, top: (box.y + box.height / 2) * scale - stage.clientHeight / 2 })
}
function remove() {
  anno.removeAnnotation(activeId.value)
  boxes.value = boxes.value.filter(b => b.id !== activeId.value)
  activeId.value = ''
  dirty.value = true
}
function unbind() {
  delete active.value.noteId
  delete active.value.detailId
  dirty.value = true
}
function valueOf(detail, field) {
  return field === 'name' ? detail.materialNameSnapshot : trimDecimal(detail[field])
}
function bound(detail, field) {
  return boxes.value.some(b => b.detailId === idOf(detail) && b.field === field)
}
function choose(row, field) {
  const detail = details.value[row]
  pending.value = detail ? { row, field, text: valueOf(detail, field), noteId: idOf(note.value), detailId: idOf(detail) } : null
  nextTick(() => binding.value?.querySelector('.chosen')?.scrollIntoView({ block: 'nearest' }))
}
function bindCurrent() {
  const { row, field, text, noteId, detailId } = pending.value
  Object.assign(active.value, { field, text, noteId, detailId })
  dirty.value = true
  const index = standard.indexOf(field) + 1
  choose(row + (index === 3 ? 1 : 0), standard[index % 3])
}
function findNotes() {
  choosing.value = true
  if (!brands.value.length) allOptions('brands').then(list => { brands.value = list }).catch(showError)
  lookup(1)
}
async function lookup(p) {
  const params = { page: p, pageSize: 10, number: number.value.trim(), department: department.value.trim(), brandId: brandId.value || undefined }
  if (date.value) {
    params.deliveredFrom = date.value + 'T00:00:00+08:00'
    params.deliveredTo = new Date(Date.parse(params.deliveredFrom) + 86400000).toISOString()
  }
  try {
    const data = await listNotes(params)
    notes.value = data.list || []
    page.value = p
    total.value = data.total
  } catch (e) { showError(e) }
}
async function loadNote(row) {
  try {
    const data = await noteDetail(idOf(row))
    note.value = data.note ?? data.Note
    details.value = data.details ?? data.Details
    showDetails.value = true
    choose(0, 'name')
    choosing.value = false
  } catch (e) { showError(e) }
}
async function save() {
  if (!anno || saving.value) return
  const missing = boxes.value.find(b => !b.text.trim())
  if (missing) { select(missing); return ElMessage.warning('请填写当前框的文字') }
  saving.value = true
  try {
    const values = boxes.value.map(box => {
      const { field, text, noteId, detailId } = box
      return { field, text: text.trim(), noteId, detailId, ...coords(anno.getAnnotationById(box.id)) }
    })
    const result = await savePhoto({ id: idOf(props.photo), version, boxes: values })
    version = result.version
    dirty.value = false
    ElMessage.success('标注已保存')
  } catch (e) { showError(e) } finally { saving.value = false }
}
async function mayLeave() {
  if (saving.value) return false
  if (!dirty.value) return true
  return ElMessageBox.confirm('图片 #' + idOf(props.photo) + ' 还有未保存的标注，确定放弃修改？', '关闭标注页', { confirmButtonText: '放弃修改', cancelButtonText: '保留编辑' }).then(() => true).catch(() => false)
}
function back() { if (!saving.value) emit('back') }
const unregister = registerTabClose(route, { beforeClose: mayLeave })
const allowSwitch = () => app.config.showTabs || mayLeave()
onBeforeRouteLeave(allowSwitch)
onBeforeRouteUpdate(allowSwitch)
function protectReload(event) {
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}
onMounted(() => {
  window.addEventListener('keydown', handleShortcut)
  window.addEventListener('beforeunload', protectReload)
  start()
})
// A detached SVG has no scale. Hide its resize handles while the tab is cached.
onDeactivated(() => {
  choosing.value = false
  suspended = true
  ready.value = false
  anno?.destroy()
  anno = null
})
onActivated(() => {
  if (!suspended) return
  suspended = false
  nextTick(start)
})
onBeforeUnmount(() => {
  unregister()
  window.removeEventListener('keydown', handleShortcut)
  window.removeEventListener('beforeunload', protectReload)
  disposed = true
  anno?.destroy()
  if (url) URL.revokeObjectURL(url)
})
</script>

<style scoped>
.ocr-editor { height:calc(100dvh - 110px); min-height:440px; display:flex; flex-direction:column; gap:12px; padding:12px; box-sizing:border-box; background:var(--el-bg-color); color:var(--el-text-color-primary) }
.workspace { flex:1; min-height:0; display:grid; grid-template-columns:minmax(0, 1fr) clamp(340px, 32%, 510px); gap:16px }
.canvas-pane { min-height:0; display:flex; flex-direction:column; gap:10px }
.stage { overflow:auto; flex:1; background:var(--el-fill-color-dark) }
.sheet { width:100%; max-width:none; display:block }
.stage :deep(.a9s-annotationlayer) { touch-action:none }
.actions { display:flex; align-items:center; gap:10px; flex-wrap:wrap }
.actions strong { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; flex:1 }
.actions > .el-button { margin:0 }
aside { min-height:0; overflow:auto; display:flex; flex-direction:column; gap:10px; padding:0 6px 0 14px; border-left:1px solid var(--el-border-color) }
aside > * { flex:none }
aside p { margin:0; color:var(--el-text-color-secondary); font-size:13px }
.edit { border:1px solid var(--el-color-success); border-left:4px solid var(--el-color-success); background:var(--el-color-success-light-9); border-radius:6px; padding:12px }
.edit strong { color:var(--el-color-success-dark-2) }
.edit canvas { display:block; width:100%; height:76px; object-fit:contain; background:var(--el-bg-color); border-radius:4px }
.entry { display:grid; grid-template-columns:105px minmax(0,1fr); gap:8px }
.edit .finish { margin-left:auto }
.edit :deep(.el-input__wrapper.is-focus) { box-shadow:0 0 0 1px var(--el-color-success) inset }
.toggle { align-self:flex-start }
.results { flex:1; display:flex; flex-direction:column; min-height:125px; border-top:1px solid var(--el-border-color); margin-top:8px }
.results h3 { font-size:14px; font-weight:600; margin:14px 0 10px }
.results h3 span { color:var(--el-text-color-secondary); margin-left:6px }
.labels { overflow:auto; align-content:start }
.labels button { display:grid; grid-template-columns:48px 72px 1fr; align-items:center; color:var(--el-text-color-regular) }
.labels span { color:var(--el-text-color-secondary) }
.labels b { font-weight:500 }
.stage.browsing :deep(.a9s-annotationlayer) { touch-action:pan-x pan-y }
.stage :deep(g.drawing .a9s-inner) { stroke:#13ce70 !important; stroke-width:3px !important; vector-effect:non-scaling-stroke }
.stage :deep(g.drawing .a9s-handle-dot) { fill:#13ce70 !important }
aside p, .binding { padding:5px 0; line-height:1.6 }
.next { color:var(--el-color-primary); font-weight:600 }
.binding { max-height:20vh; overflow:auto; border-block:1px solid var(--el-border-color) }
.cells { display:grid; grid-template-columns:32px 2fr 1fr 1fr; align-items:center; text-align:center; gap:3px }
button:not(.el-button) { background:var(--el-fill-color-light); color:var(--el-text-color-primary); padding:8px; cursor:pointer; overflow-wrap:anywhere; border:1px solid transparent; border-radius:4px }
button.used { color:var(--el-color-success) }
button.chosen,button:not(.el-button):hover { border-color:var(--el-color-primary); background:var(--el-color-primary-light-9); color:var(--el-color-primary) }
.edit,.notes,.labels { display:grid; gap:8px }
.labels button,.notes button { text-align:left }
.filters { display:flex; gap:8px; flex-wrap:wrap; margin-bottom:16px }
.filters > * { flex:1 1 125px }
@media(max-width:767px){
  .ocr-editor { height:calc(100dvh - 70px); padding:6px; gap:6px }
  aside { border:0; padding:0 4px }
  .edit canvas { height:54px }
  .workspace { grid-template-columns:minmax(0,1fr); grid-template-rows:47% minmax(0,1fr); gap:10px }
  .actions { gap:4px }
  button,.el-button { min-height:44px }
  .actions strong { display:none }
  .binding { max-height:22vh }
}
</style>
