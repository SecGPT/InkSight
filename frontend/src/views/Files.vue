<script setup>
import { ref, computed, watch, onActivated, onMounted, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { api, apiState, describeErr } from '../api'
import { toast } from '../store'
import { fmtTime, fmtSize } from '../format'
import Modal from '../components/Modal.vue'
import Drawer from '../components/Drawer.vue'
import RecordPreview from '../components/RecordPreview.vue'
import DateRangePicker from '../components/DateRangePicker.vue'
import Pager from '../components/Pager.vue'

const router = useRouter()

const list = ref([]), total = ref(0), page = ref(1), pageSize = ref(15)
// 列筛选行：字段与表头列顺序一致（文件名/格式/尺寸/大小/备注/上传时间范围），服务端过滤+分页
const emptyFlt = () => ({ start: '', end: '', name: '', format: '', dims: '', size: '', remark: '' })
const flt = ref(emptyFlt())
const fltActive = computed(() => Object.values(flt.value).some(v => String(v).trim() !== ''))
const loading = ref(false)
const selected = ref([]) // 已选文件ID
const editModal = ref({ show: false, id: 0, name: '', remark: '' })
const delModal = ref({ show: false, id: 0 })
const batchDelModal = ref({ show: false })

// 批量识别模态框：config(配置) → running(执行中) → done(结果)
const batchRec = ref({ show: false, mode: 'config', version: 'auto', enableCls: false, force: false, results: [], ok: 0, fail: 0 })

// 识别记录抽屉（主从结构）：列表 → 点击行/查看抽屉内切详情 → 可选跳识别页联动
const recList = ref({ show: false, file: null, view: 'list', list: [], total: 0, loading: false, detail: null, detailLoading: false })
const recDetail = computed(() => recList.value.detail)
// 抽屉内搜索：列表按 版本/时间/文本 过滤；详情行级按 行文本 过滤（字段与列展示顺序一致）
const recKw = ref(''), lineKw = ref('')
const filteredRecs = computed(() => {
  const k = recKw.value.trim().toLowerCase()
  if (!k) return recList.value.list
  return recList.value.list.filter(r => [r.version || '', fmtTime(r.created_at), r.display_text || '']
    .some(v => String(v).toLowerCase().includes(k)))
})
const filteredDetailLines = computed(() => {
  const k = lineKw.value.trim().toLowerCase()
  const pairs = (recDetail.value?.boxes || []).map((b, i) => [b, i])
  if (!k) return pairs
  return pairs.filter(([b]) => (b.text || '').toLowerCase().includes(k))
})
const drawerTitle = computed(() => recList.value.view === 'detail' && recDetail.value
  ? `识别详情 · #${recDetail.value.id}`
  : `识别记录 · ${recList.value.file?.file_name || ''}`)
async function openRecList(f) {
  recKw.value = ''; lineKw.value = ''
  recList.value = { show: true, file: f, view: 'list', list: [], total: 0, loading: true, detail: null, detailLoading: false }
  try {
    const r = await api(`/v1/inksight/history?file_id=${f.id}&page=1&page_size=50`)
    recList.value.list = r.payload.list || []
    recList.value.total = r.payload.total
  } catch (e) {
    toast(describeErr(e), true)
  } finally { recList.value.loading = false }
}
// 列表行/查看 → 抽屉内加载记录详情（抽屉不关闭）
async function viewRec(id) {
  recList.value.detail = null
  recList.value.view = 'detail'
  lineKw.value = ''
  recList.value.detailLoading = true
  try {
    const r = await api(`/v1/inksight/history/${id}`)
    recList.value.detail = r.payload
  } catch (e) {
    toast(describeErr(e), true)
    recList.value.view = 'list'
  } finally { recList.value.detailLoading = false }
}
function backToList() { recList.value.view = 'list' }
function closeDrawer() { recList.value.show = false; recList.value.view = 'list' }
// 详情跳识别页：走 ?record= 通路（三视图联动横幅只读查看）
function openInRecognize(id) {
  recList.value.show = false
  router.push({ path: '/recognize', query: { record: id } })
}
function scoreCls(score) { return score >= 0.9 ? 'ok' : score >= 0.75 ? 'mid' : 'low' }

const THUMB_PDF = 'data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="42" height="42"><rect width="42" height="42" rx="7" fill="#f1f4f9"/><path d="M14 10h10l5 5v17H14z" fill="none" stroke="#8f97a8" stroke-width="1.6"/><text x="21" y="35" font-size="7" text-anchor="middle" fill="#8f97a8" font-family="sans-serif">PDF</text></svg>')
const thumbUrl = f => f.format === 'pdf' ? `${apiState.base}/v1/inksight/files/${f.id}/page/1/image` : `${apiState.base}/v1/inksight/files/${f.id}/image`
function onThumbError(e) { e.target.src = THUMB_PDF }

// 图片查看器（灯箱）：全屏舞台统一大小，图片 contain 铺满；向左/向右旋转、
// 按钮/滚轮缩放、重置；Esc/遮罩/按钮关闭。
// 适配模型：视觉框 = 旋转后宽高互换 → fitScale = min(stageW/visW, stageH/visH)（上限3防小图过度糊），
// 图片本体按未旋转绘制尺寸布局，transform rotate 绕自身中心，旋转后视觉框恰好在舞台内 contain。
const viewer = ref({ show: false, src: '', name: '', meta: '' })
const ivRot = ref(0), ivZoom = ref(1)
const ivW = ref(0), ivH = ref(0) // 未旋转绘制尺寸（px）
const ivPan = ref({ x: 0, y: 0 }) // 缩放后平移量（屏幕坐标）
const ivDrag = ref(false) // 拖动中（鼠标样式 grabbing）
const ivFull = ref(false) // 全屏查看（面板铺满整屏）
const stageRef = ref(null)
let ivImg = null
const IV_MAX_FIT = 3

function openViewer(f) {
  viewer.value = {
    show: true,
    src: thumbUrl(f),
    name: f.file_name,
    meta: `${f.format.toUpperCase()} · ${f.width}×${f.height} · ${fmtSize(f.file_size)}`,
  }
  ivRot.value = 0; ivZoom.value = 1; ivImg = null; ivFull.value = false
  ivPan.value = { x: 0, y: 0 }
}
function closeViewer() { viewer.value.show = false }
// 全屏/退出全屏：面板尺寸变化后重新适配图片
function toggleFull() { ivFull.value = !ivFull.value; nextTick(fitIv) }
function onIvLoad(e) { ivImg = e.target; fitIv() }
function fitIv() {
  const el = stageRef.value, im = ivImg
  if (!el || !im || !im.naturalWidth) return
  const swap = ((ivRot.value % 180) + 180) % 180 !== 0
  const visW = swap ? im.naturalHeight : im.naturalWidth
  const visH = swap ? im.naturalWidth : im.naturalHeight
  const s = Math.min(el.clientWidth / visW, el.clientHeight / visH, IV_MAX_FIT) * ivZoom.value
  ivW.value = Math.round(im.naturalWidth * s)
  ivH.value = Math.round(im.naturalHeight * s)
  clampPan()
}
// 平移范围钳制：仅允许拖到图片边缘（无超出时不动）
function clampPan() {
  const el = stageRef.value
  if (!el) return
  const swap = ((ivRot.value % 180) + 180) % 180 !== 0
  const visW = swap ? ivH.value : ivW.value
  const visH = swap ? ivW.value : ivH.value
  const mx = Math.max(0, (visW - el.clientWidth) / 2)
  const my = Math.max(0, (visH - el.clientHeight) / 2)
  ivPan.value = {
    x: Math.min(mx, Math.max(-mx, ivPan.value.x)),
    y: Math.min(my, Math.max(-my, ivPan.value.y)),
  }
}
const ivStyle = computed(() => ({
  width: ivW.value + 'px', height: ivH.value + 'px',
  transform: `translate(calc(-50% + ${ivPan.value.x}px), calc(-50% + ${ivPan.value.y}px)) rotate(${ivRot.value}deg)`,
}))
/* 拖动平移（缩放后图片超出舞台）：按下拖动、松开结束，鼠标 grab/grabbing */
let ivDragStart = null
function onIvMouseDown(e) {
  ivDragStart = { x: e.clientX - ivPan.value.x, y: e.clientY - ivPan.value.y }
  ivDrag.value = true
  window.addEventListener('mousemove', onIvMouseMove)
  window.addEventListener('mouseup', onIvMouseUp)
}
function onIvMouseMove(e) {
  if (!ivDragStart) return
  ivPan.value = { x: e.clientX - ivDragStart.x, y: e.clientY - ivDragStart.y }
  clampPan()
}
function onIvMouseUp() {
  ivDragStart = null
  ivDrag.value = false
  window.removeEventListener('mousemove', onIvMouseMove)
  window.removeEventListener('mouseup', onIvMouseUp)
}
function rotateIv(d) { ivRot.value = (ivRot.value + d + 360) % 360; ivPan.value = { x: 0, y: 0 }; fitIv() }
function zoomIv(f) { ivZoom.value = Math.min(8, Math.max(0.2, ivZoom.value * f)); fitIv() }
function resetIv() { ivRot.value = 0; ivZoom.value = 1; ivPan.value = { x: 0, y: 0 }; fitIv() }
function onIvWheel(e) { zoomIv(e.deltaY < 0 ? 1.1 : 1 / 1.1) }
// Esc：全屏时先退出全屏，否则关闭查看器
function onViewerKey(e) {
  if (!viewer.value.show) return
  if (e.key === 'Escape') {
    if (ivFull.value) { ivFull.value = false; nextTick(fitIv) }
    else closeViewer()
  }
}
onMounted(() => {
  document.addEventListener('keydown', onViewerKey)
  window.addEventListener('resize', fitIv)
})

const pageIds = computed(() => list.value.map(f => f.id))
const allChecked = computed(() => pageIds.value.length > 0 && pageIds.value.every(id => selected.value.includes(id)))
const someChecked = computed(() => pageIds.value.some(id => selected.value.includes(id)) && !allChecked.value)

function toggle(id) {
  const i = selected.value.indexOf(id)
  if (i >= 0) selected.value.splice(i, 1)
  else selected.value.push(id)
}
function toggleAll() {
  if (allChecked.value) selected.value = selected.value.filter(id => !pageIds.value.includes(id))
  else selected.value = [...new Set([...selected.value, ...pageIds.value])]
}
function clearSelection() { selected.value = [] }

async function load() {
  loading.value = true
  try {
    const q = new URLSearchParams()
    q.set('page', String(page.value)); q.set('page_size', String(pageSize.value))
    for (const [k, v] of Object.entries({ name: flt.value.name, start: flt.value.start, end: flt.value.end, format: flt.value.format, dims: flt.value.dims, size: flt.value.size, remark: flt.value.remark })) {
      const s = String(v).trim()
      if (s) q.set(k, s)
    }
    const r = await api(`/v1/inksight/files?${q.toString()}`)
    const d = r.payload
    list.value = d.list || []
    total.value = d.total
    page.value = d.page
    pageSize.value = d.page_size
    clearSelection()
  } catch (e) {
    toast(describeErr(e), true)
  } finally { loading.value = false }
}

function search() { page.value = 1; load() }
// 任一筛选变更后防抖应用（下拉/输入统一走此路径，重置到第 1 页）
let fltTimer = null
watch(flt, () => { clearTimeout(fltTimer); fltTimer = setTimeout(search, 400) }, { deep: true })
function clearFlt() { flt.value = emptyFlt() }
function onPager(p) { page.value = p.page; pageSize.value = p.pageSize; load() }

function openEdit(f) { editModal.value = { show: true, id: f.id, name: f.file_name || '', remark: f.remark || '' } }
async function saveEdit() {
  try {
    await api(`/v1/inksight/files/${editModal.value.id}`, {
      method: 'PUT', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ file_name: editModal.value.name, remark: editModal.value.remark }),
    })
    toast('已保存')
    editModal.value.show = false
    load()
  } catch (e) { toast(describeErr(e), true) }
}
function openDel(id) { delModal.value = { show: true, id } }
async function doDel() {
  try {
    await api(`/v1/inksight/files/${delModal.value.id}`, { method: 'DELETE' })
    toast('已删除')
    delModal.value.show = false
    load()
  } catch (e) { toast(describeErr(e), true) }
}
async function doBatchDel() {
  try {
    const r = await api('/v1/inksight/files/batch-delete', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids: selected.value }),
    })
    const fails = r.payload.fails || []
    toast(`已删除 ${r.payload.deleted} 个文件${fails.length ? `，${fails.length} 个失败` : ''}`, fails.length > 0)
    batchDelModal.value.show = false
    load()
  } catch (e) { toast(describeErr(e), true) }
}

// 批量识别（单行"识别"按钮 = 预选该文件后打开配置）
function openBatchRec(ids) {
  selected.value = [...ids]
  batchRec.value = { show: true, mode: 'config', version: 'auto', enableCls: false, force: false, results: [], ok: 0, fail: 0 }
}
async function runBatchRec() {
  const ids = [...selected.value]
  batchRec.value.mode = 'running'
  try {
    const r = await api('/v1/inksight/ocr/batch', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ file_ids: ids, version: batchRec.value.version, enable_cls: batchRec.value.enableCls, force: batchRec.value.force }),
    })
    batchRec.value.results = r.payload.list || []
    batchRec.value.ok = r.payload.ok
    batchRec.value.fail = r.payload.fail
    batchRec.value.mode = 'done'
  } catch (e) {
    batchRec.value.mode = 'config'
    toast(describeErr(e), true)
  }
}

onMounted(load)
onActivated(load)
</script>

<template>
  <div class="page card fill-card">
    <div class="card-head">
      <div class="card-title">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7a2 2 0 0 1 2-2h4l2 3h6a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2Z"/></svg>
        文件管理
      </div>
      <div class="card-extra">
        <span class="hint">删除文件将连带其识别记录</span>
        <span class="v-sep"></span>
        <div class="sel-group">
          <span class="cnt" :class="{ on: selected.length }">已选 <b>{{ selected.length }}</b> 项</span>
          <button class="btn sm" :disabled="!selected.length" @click="openBatchRec([...selected])">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7V5a2 2 0 0 1 2-2h2"/><path d="M17 3h2a2 2 0 0 1 2 2v2"/><path d="M21 17v2a2 2 0 0 1-2 2h-2"/><path d="M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M7 8h8"/><path d="M7 12h11"/><path d="M7 16h6"/></svg>
            批量识别
          </button>
          <button class="btn sm ghost danger" :disabled="!selected.length" @click="batchDelModal.show = true">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="m6 6 1 15h10l1-15"/></svg>
            批量删除
          </button>
          <button class="btn sm ghost" :disabled="!selected.length" @click="clearSelection">取消选择</button>
        </div>
        <span class="v-sep"></span>
      </div>
    </div>
    <div class="card-body">
      <!-- 列筛选工具条：字段与表格列顺序一致；枚举列下拉，大小列支持单位 -->
      <div class="filter-bar">
        <input v-model="flt.name" type="text" placeholder="文件名">
        <select v-model="flt.format" class="w-sm"><option value="">全部格式</option><option>png</option><option>jpeg</option><option>bmp</option><option>webp</option><option>tiff</option><option>gif</option><option>pdf</option></select>
        <input v-model="flt.dims" type="text" class="w-sm" placeholder="尺寸 如 1024">
        <input v-model="flt.size" type="text" class="w-sm" placeholder="大小 如 >=1MB">
        <input v-model="flt.remark" type="text" class="w-lg" placeholder="备注">
        <DateRangePicker v-model:start="flt.start" v-model:end="flt.end" placeholder="上传时间" />
        <button class="btn sm ghost" :disabled="!fltActive" @click="clearFlt">清空筛选</button>
      </div>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th class="chk-col"><input type="checkbox" :checked="allChecked" :indeterminate.prop="someChecked" @change="toggleAll"></th>
              <th style="width:56px">序号</th><th style="width:58px">预览</th>
              <th>文件名</th><th style="width:70px">格式</th><th style="width:86px">尺寸</th>
              <th style="width:76px">大小</th><th>备注</th><th style="width:140px">上传时间</th><th style="width:164px">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading"><td colspan="10"><div class="loading-row"><span class="spin"></span>加载中…</div></td></tr>
            <tr v-else-if="!list.length"><td colspan="10"><div class="empty">{{ fltActive ? '未找到匹配文件' : '暂无上传文件' }}</div></td></tr>
            <tr v-for="(f, idx) in list" v-else :key="f.id">
              <td class="chk-col"><input type="checkbox" :checked="selected.includes(f.id)" @change="toggle(f.id)"></td>
              <td class="idx-td">{{ (page - 1) * pageSize + idx + 1 }}</td>
              <td><img class="thumb zoomable" loading="lazy" :src="thumbUrl(f)" :alt="f.format" :title="f.file_name" @error="onThumbError" @click.stop="openViewer(f)"></td>
              <td class="name" :title="f.file_name">{{ f.file_name }}</td>
              <td><span class="badge gray">{{ f.format }}</span></td>
              <td class="time">{{ f.width }}×{{ f.height }}</td>
              <td class="time">{{ fmtSize(f.file_size) }}</td>
              <td class="preview">{{ f.remark || '' }}</td>
              <td class="time">{{ fmtTime(f.created_at) }}</td>
              <td>
                <div class="acts">
                  <button class="act-btn" title="识别记录" @click="openRecList(f)">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
                  </button>
                  <button class="act-btn" title="识别此文件" @click="openBatchRec([f.id])">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7V5a2 2 0 0 1 2-2h2"/><path d="M17 3h2a2 2 0 0 1 2 2v2"/><path d="M21 17v2a2 2 0 0 1-2 2h-2"/><path d="M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M7 8h8"/><path d="M7 12h11"/><path d="M7 16h6"/></svg>
                  </button>
                  <button class="act-btn" title="编辑" @click="openEdit(f)">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m14.5 4.5 5 5L8 21H3v-5Z"/><path d="m12.5 6.5 5 5"/></svg>
                  </button>
                  <button class="act-btn danger" title="删除" @click="openDel(f.id)">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="m6 6 1 15h10l1-15"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <Pager :total="total" :page="page" :page-size="pageSize" unit="个" @change="onPager" />
    </div>
  </div>

  <Modal :show="editModal.show" title="编辑文件信息" ok-text="保存" @close="editModal.show = false" @ok="saveEdit">
    <div class="field"><label>文件名</label><input v-model="editModal.name" type="text"></div>
    <div class="field"><label>备注</label><input v-model="editModal.remark" type="text" placeholder="可选"></div>
  </Modal>

  <Modal :show="delModal.show" title="删除文件" ok-text="删除" danger @close="delModal.show = false" @ok="doDel">
    <div class="modal-msg">删除文件将连带其<b>全部识别记录</b>，确定删除？</div>
  </Modal>

  <Modal :show="batchDelModal.show" title="批量删除文件" ok-text="全部删除" danger @close="batchDelModal.show = false" @ok="doBatchDel">
    <div class="modal-msg">确定删除已选的 <b>{{ selected.length }}</b> 个文件？将连带其<b>全部识别记录</b>，该操作不可恢复。</div>
  </Modal>

  <!-- 批量识别 -->
  <Modal :show="batchRec.show" :title="`批量识别（${selected.length} 个文件）`"
    :ok-text="batchRec.mode === 'config' ? '开始识别' : (batchRec.mode === 'running' ? '识别中…' : '完成')"
    :danger="false"
    @close="batchRec.mode !== 'running' && (batchRec.show = false)"
    @ok="batchRec.mode === 'config' ? runBatchRec() : (batchRec.mode === 'done' && (batchRec.show = false))">
    <template v-if="batchRec.mode === 'config'">
      <div class="field">
        <label>模型版本</label>
        <select v-model="batchRec.version" style="width:100%">
          <option value="auto">自动 (v6 &gt; v5 &gt; v4)</option>
          <option value="v6">PP-OCRv6</option>
          <option value="v5">PP-OCRv5</option>
          <option value="v4">PP-OCRv4</option>
        </select>
      </div>
      <div class="setting-row" style="border-bottom:none;padding-top:4px">
        <div><b>180° 方向校正</b><div class="desc">对上下颠倒的文本做方向校正</div></div>
        <label class="switch"><input v-model="batchRec.enableCls" type="checkbox"><span class="slider"></span></label>
      </div>
      <div class="setting-row" style="border-bottom:none">
        <div><b>强制重新识别</b><div class="desc">忽略缓存，总是重新执行识别</div></div>
        <label class="switch"><input v-model="batchRec.force" type="checkbox"><span class="slider"></span></label>
      </div>
    </template>
    <template v-else-if="batchRec.mode === 'running'">
      <div class="modal-msg" style="text-align:center;padding:22px 0">
        <span class="spin" style="border-color:rgba(37,99,235,.25);border-top-color:var(--primary)"></span>
        正在识别 {{ selected.length }} 个文件，请稍候…
      </div>
    </template>
    <template v-else>
      <div class="res-meta" style="margin-bottom:10px">
        <span class="badge green">成功 {{ batchRec.ok }}</span>
        <span v-if="batchRec.fail" class="badge red">失败 {{ batchRec.fail }}</span>
      </div>
      <div class="batch-run-list">
        <div v-for="it in batchRec.results" :key="it.file_id" class="batch-run-item" :class="{ err: !it.ok }">
          <span class="nm" :title="it.file_name">{{ it.file_name || `文件#${it.file_id}` }}</span>
          <template v-if="it.ok">
            <span class="badge blue">{{ it.version }}</span>
            <span class="info">{{ it.cached ? '缓存' : it.cost_time.toFixed(2) + 's' }} · {{ it.num_lines }} 行</span>
          </template>
          <span v-else class="info" style="color:var(--red)">{{ it.error }}</span>
        </div>
      </div>
    </template>
  </Modal>

  <!-- 该文件的历史识别记录（右侧主从抽屉：列表 → 详情，抽屉不关闭） -->
  <Drawer :show="recList.show" :title="drawerTitle" @close="closeDrawer">
    <div v-if="recList.loading" class="loading-row"><span class="spin"></span>加载中…</div>

    <!-- 列表视图 -->
    <template v-else-if="recList.view === 'list'">
      <div class="res-meta" style="margin-bottom:10px">
        <span class="badge gray">{{ recKw.trim() ? `匹配 ${filteredRecs.length} / ${recList.total} 条` : `共 ${recList.total} 条记录` }}</span>
        <div class="search-box grow" style="margin-left:auto">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>
          <input v-model="recKw" type="text" placeholder="搜索版本 / 时间 / 文本…">
        </div>
      </div>
      <div v-if="!recList.list.length" class="empty" style="padding:20px 0">此文件暂无识别记录</div>
      <div v-else-if="!filteredRecs.length" class="empty" style="padding:20px 0">未找到匹配记录</div>
      <div v-else class="rec-list">
        <div v-for="r in filteredRecs" :key="r.id" class="rec-row" @click="viewRec(r.id)">
          <span class="badge blue">{{ r.version }}</span>
          <span class="info">{{ fmtTime(r.created_at) }}</span>
          <span class="nm" :title="r.display_text">{{ r.display_text || '（无文本）' }}</span>
          <span v-if="r.cached" class="badge green">缓存</span>
          <span class="info">{{ r.num_boxes }} 行 · {{ (r.cost_ms / 1000).toFixed(2) }}s</span>
          <button class="btn sm" @click.stop="viewRec(r.id)">查看</button>
        </div>
      </div>
      <div v-if="recList.total > recList.list.length" class="hint" style="margin-top:8px">仅显示最近 {{ recList.list.length }} 条，更早记录请在「识别历史」页搜索</div>
    </template>

    <!-- 详情视图 -->
    <div v-else-if="recList.detailLoading" class="loading-row"><span class="spin"></span>加载中…</div>
    <template v-else-if="recDetail">
      <div class="res-meta" style="margin-bottom:4px">
        <span class="badge blue">PP-{{ recDetail.version.toUpperCase() }}</span>
        <span class="badge gray">{{ fmtTime(recDetail.created_at) }}</span>
        <span class="badge gray">{{ (recDetail.cost_ms / 1000).toFixed(2) }}s · {{ recDetail.num_boxes }} 行</span>
        <span v-if="recDetail.cached" class="badge green">缓存</span>
        <span v-if="recDetail.text_layer" class="badge violet">文本层</span>
        <span v-if="recDetail.rotation" class="badge amber">已转正 {{ recDetail.rotation }}°</span>
        <span v-if="recDetail.clarity" class="badge" :class="recDetail.clarity < 0.45 ? 'orange' : 'gray'">清晰度 {{ Math.round(recDetail.clarity * 100) }}%</span>
        <button class="btn sm ghost" style="margin-left:auto" @click="backToList">← 返回列表</button>
      </div>
      <div class="hint" style="margin-bottom:10px">{{ recDetail.file_name }}</div>
      <RecordPreview :record="recDetail" />
      <div class="detail-label">识别全文</div>
      <pre class="detail-text">{{ recDetail.display_text || '（无文本）' }}</pre>
      <div class="detail-label" style="display:flex;align-items:center;gap:10px">
        行级结果
        <div class="search-box grow" style="margin-left:auto">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>
          <input v-model="lineKw" type="text" placeholder="搜索行文本…">
        </div>
      </div>
      <div v-if="!recDetail.boxes || !recDetail.boxes.length" class="empty" style="padding:16px 0">无行级数据</div>
      <div v-else class="lines-box drawer-lines">
        <div v-if="!filteredDetailLines.length" class="empty" style="padding:14px 0">未找到匹配行</div>
        <div v-for="[l, i] in filteredDetailLines" :key="i" class="line-item">
          <span v-if="l.page" class="pg-tag">P{{ l.page }}</span>
          <span class="idx">{{ i + 1 }}</span>
          <span class="txt">{{ l.text }}</span>
          <span v-if="l.score != null" class="sc" :class="scoreCls(l.score)">{{ (l.score * 100).toFixed(0) }}%</span>
        </div>
      </div>
      <div style="margin-top:12px">
        <button class="btn sm" @click="openInRecognize(recDetail.id)">在识别页打开（标注三视图联动）</button>
      </div>
    </template>
  </Drawer>

  <!-- 图片查看器（灯箱）：固定大小弹框（不随图片变化），工具栏在图片下方；Esc/遮罩关闭 -->
  <Teleport to="body">
    <div v-if="viewer.show" class="img-viewer" @click="closeViewer">
      <div class="iv-panel" :class="{ full: ivFull }" @wheel.prevent="onIvWheel">
        <div class="iv-meta" @click.stop>
          <span class="iv-name" :title="viewer.name">{{ viewer.name }}</span>
          <span class="iv-info">{{ viewer.meta }}</span>
        </div>
        <div ref="stageRef" class="iv-stage" @click="closeViewer">
          <img class="iv-img" :class="{ pannable: ivZoom > 1, dragging: ivDrag }" :src="viewer.src"
            :alt="viewer.name" :style="ivStyle" draggable="false"
            @load="onIvLoad" @mousedown.prevent="onIvMouseDown" @click.stop>
        </div>
        <div class="iv-toolbar" @click.stop>
          <button title="向左旋转 90°" @click="rotateIv(-90)">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="1 4 1 10 7 10"/><path d="M3.51 15a9 9 0 1 0 2.13-9.36L1 10"/></svg>
          </button>
          <button title="向右旋转 90°" @click="rotateIv(90)">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
          </button>
          <span class="iv-sep"></span>
          <button title="缩小" @click="zoomIv(1 / 1.25)">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/><line x1="8" y1="11" x2="14" y2="11"/></svg>
          </button>
          <span class="iv-zoom">{{ Math.round(ivZoom * 100) }}%</span>
          <button title="放大" @click="zoomIv(1.25)">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/><line x1="11" y1="8" x2="11" y2="14"/><line x1="8" y1="11" x2="14" y2="11"/></svg>
          </button>
          <button title="重置视图" @click="resetIv">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 3-6.7"/><polyline points="3 4 3 9 8 9"/></svg>
          </button>
          <button :title="ivFull ? '退出全屏' : '全屏查看'" @click="toggleFull">
            <svg v-if="!ivFull" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="15 3 21 3 21 9"/><polyline points="9 21 3 21 3 15"/><line x1="21" y1="3" x2="14" y2="10"/><line x1="3" y1="21" x2="10" y2="14"/></svg>
            <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/><line x1="14" y1="10" x2="21" y2="3"/><line x1="3" y1="21" x2="10" y2="14"/></svg>
          </button>
          <span class="iv-sep"></span>
          <button class="danger" title="关闭 (Esc)" @click="closeViewer">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
