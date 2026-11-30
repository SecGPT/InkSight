<script setup>
import { ref, computed, watch, onActivated, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { api, describeErr } from '../api'
import { toast } from '../store'
import { fmtTime } from '../format'
import Modal from '../components/Modal.vue'
import Pager from '../components/Pager.vue'
import DateRangePicker from '../components/DateRangePicker.vue'

const router = useRouter()

const list = ref([]), total = ref(0), page = ref(1), pageSize = ref(15)
// 列筛选行：字段与表头列顺序一致（文件名/版本/行数/耗时/文本预览/时间范围），服务端过滤+分页
const emptyFlt = () => ({ start: '', end: '', name: '', version: '', lines: '', cost: '', text: '' })
const flt = ref(emptyFlt())
const fltActive = computed(() => Object.values(flt.value).some(v => String(v).trim() !== ''))
const loading = ref(false)
const selected = ref([]) // 已选记录ID
const correctModal = ref({ show: false, id: 0, text: '' })
const delModal = ref({ show: false, id: 0 })
const batchDelModal = ref({ show: false })

const pageIds = computed(() => list.value.map(h => h.id))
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
    for (const [k, v] of Object.entries({ keyword: flt.value.text, start: flt.value.start, end: flt.value.end, file_name: flt.value.name, version: flt.value.version, lines: flt.value.lines, cost: flt.value.cost })) {
      const s = String(v).trim()
      if (s) q.set(k, s)
    }
    const r = await api(`/v1/inksight/history?${q.toString()}`)
    const d = r.payload
    list.value = d.list || []
    total.value = d.total
    page.value = d.page
    pageSize.value = d.page_size
    clearSelection() // 翻页/搜索后重置选择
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

function view(id) {
  router.push({ path: '/recognize', query: { record: id } })
}
function openCorrect(h) { correctModal.value = { show: true, id: h.id, text: h.display_text || '' } }
async function saveCorrect() {
  try {
    await api(`/v1/inksight/history/${correctModal.value.id}`, {
      method: 'PUT', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ corrected_text: correctModal.value.text }),
    })
    toast('修正已保存')
    correctModal.value.show = false
    load()
  } catch (e) { toast(describeErr(e), true) }
}
function openDel(id) { delModal.value = { show: true, id } }
async function doDel() {
  try {
    await api(`/v1/inksight/history/${delModal.value.id}`, { method: 'DELETE' })
    toast('已删除')
    delModal.value.show = false
    load()
  } catch (e) { toast(describeErr(e), true) }
}
async function doBatchDel() {
  try {
    const r = await api('/v1/inksight/history/batch-delete', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids: selected.value }),
    })
    toast(`已删除 ${r.payload.deleted} 条记录`)
    batchDelModal.value.show = false
    load()
  } catch (e) { toast(describeErr(e), true) }
}

onMounted(load)
onActivated(load) // keep-alive 下重新进入页面时刷新
</script>

<template>
  <div class="page card fill-card">
    <div class="card-head">
      <div class="card-title">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
        识别历史
      </div>
      <div class="card-extra">
        <div class="sel-group">
          <span class="cnt" :class="{ on: selected.length }">已选 <b>{{ selected.length }}</b> 项</span>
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
      <!-- 列筛选工具条：字段与表格列顺序一致；枚举列下拉，数值列支持比较表达式 -->
      <div class="filter-bar">
        <input v-model="flt.name" type="text" placeholder="文件名">
        <select v-model="flt.version" class="w-sm"><option value="">全部版本</option><option>v6</option><option>v5</option><option>v4</option><option>mock</option></select>
        <input v-model="flt.lines" type="text" class="w-sm" placeholder="行数 如 ≥10">
        <input v-model="flt.cost" type="text" class="w-sm" placeholder="耗时秒 如 >0.5">
        <input v-model="flt.text" type="text" class="w-lg" placeholder="文本预览">
        <DateRangePicker v-model:start="flt.start" v-model:end="flt.end" placeholder="识别时间" />
        <button class="btn sm ghost" :disabled="!fltActive" @click="clearFlt">清空筛选</button>
      </div>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th class="chk-col"><input type="checkbox" :checked="allChecked" :indeterminate.prop="someChecked" @change="toggleAll"></th>
              <th style="width:56px">序号</th><th>文件名</th>
              <th style="width:64px">版本</th><th style="width:52px">行数</th><th style="width:66px">耗时</th>
              <th>文本预览</th><th style="width:140px">时间</th><th style="width:130px">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading"><td colspan="9"><div class="loading-row"><span class="spin"></span>加载中…</div></td></tr>
            <tr v-else-if="!list.length"><td colspan="9"><div class="empty">{{ fltActive ? '未找到匹配记录' : '暂无识别记录' }}</div></td></tr>
            <tr v-for="(h, idx) in list" v-else :key="h.id">
              <td class="chk-col"><input type="checkbox" :checked="selected.includes(h.id)" @change="toggle(h.id)"></td>
              <td class="idx-td">{{ (page - 1) * pageSize + idx + 1 }}</td>
              <td class="name" :title="h.file_name">{{ h.file_name || '-' }}</td>
              <td><span class="badge blue">{{ h.version }}</span></td>
              <td>{{ h.num_boxes }}</td>
              <td class="time">{{ h.cost_ms != null ? (h.cost_ms / 1000).toFixed(2) + 's' : '-' }}</td>
              <td class="preview" :title="h.display_text">{{ h.display_text || '' }}</td>
              <td class="time">{{ fmtTime(h.created_at) }}</td>
              <td>
                <div class="acts">
                  <button class="act-btn" title="查看" @click="view(h.id)">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
                  </button>
                  <button class="act-btn" title="修正文本" @click="openCorrect(h)">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m14.5 4.5 5 5L8 21H3v-5Z"/><path d="m12.5 6.5 5 5"/></svg>
                  </button>
                  <button class="act-btn danger" title="删除" @click="openDel(h.id)">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="m6 6 1 15h10l1-15"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <Pager :total="total" :page="page" :page-size="pageSize" unit="条" @change="onPager" />
    </div>
  </div>

  <Modal :show="correctModal.show" title="修正识别文本" ok-text="保存修正" @close="correctModal.show = false" @ok="saveCorrect">
    <div class="field">
      <label>识别文本</label>
      <textarea v-model="correctModal.text" rows="6"></textarea>
    </div>
  </Modal>

  <Modal :show="delModal.show" title="删除识别记录" ok-text="删除" danger @close="delModal.show = false" @ok="doDel">
    <div class="modal-msg">确定删除这条识别记录？该操作不可恢复。</div>
  </Modal>

  <Modal :show="batchDelModal.show" title="批量删除识别记录" ok-text="全部删除" danger @close="batchDelModal.show = false" @ok="doBatchDel">
    <div class="modal-msg">确定删除已选的 <b>{{ selected.length }}</b> 条识别记录？该操作不可恢复。</div>
  </Modal>
</template>
