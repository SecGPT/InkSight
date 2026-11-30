<script setup>
import { ref, computed, onMounted, onActivated } from 'vue'
import { useRouter } from 'vue-router'
import { api, describeErr } from '../api'
import { fmtTime } from '../format'
import DateRangePicker from '../components/DateRangePicker.vue'

const router = useRouter()

const d = ref(null)
const loadErr = ref('')

async function load() {
  loadErr.value = ''
  try {
    const r = await api('/v1/inksight/dashboard')
    d.value = r.payload
  } catch (e) {
    loadErr.value = describeErr(e)
  }
}

const statCards = computed(() => {
  if (!d.value) return []
  return [
    { k: '累计识别', v: d.value.records_total, sub: '次', cls: 'blue' },
    { k: '今日识别', v: d.value.records_today, sub: '次', cls: 'green' },
    { k: '累计文本行', v: d.value.lines_total, sub: '行', cls: 'violet' },
    { k: '图片文件', v: d.value.files_total, sub: '个', cls: 'amber' },
  ]
})

const barMax = computed(() => {
  if (!d.value) return 1
  return Math.max(1, ...(d.value.seven_days || []).map(x => x.count))
})

// 最近识别列筛选：字段与表头列顺序一致（前端过滤，数据为最近若干条）
const emptyFlt = () => ({ start: '', end: '', name: '', version: '', lines: '', cost: '', text: '' })
const flt = ref(emptyFlt())
// cmpMatch 数值比较表达式："10"、">10"、">=10"、"<10"、"<=10"；无效表达式恒真
function cmpMatch(expr, v) {
  const m = String(expr).trim().match(/^(>=|<=|>|<|=)?\s*([\d.]+)$/)
  if (!expr.trim() || !m) return true
  const n = parseFloat(m[2]); const op = m[1] || '='
  return op === '>=' ? v >= n : op === '<=' ? v <= n : op === '>' ? v > n : op === '<' ? v < n : v === n
}
const filteredRecent = computed(() => {
  const list = d.value?.recent || []
  const f = flt.value
  const nm = f.name.trim().toLowerCase(), ver = f.version
  const ln = f.lines.trim(), cs = f.cost.trim(), tx = f.text.trim().toLowerCase()
  const st = f.start.trim(), en = f.end.trim()
  if (!nm && !ver && !ln && !cs && !tx && !st && !en) return list
  return list.filter(h => {
    if (nm && !(h.file_name || '').toLowerCase().includes(nm)) return false
    if (ver && (h.version || '') !== ver) return false
    if (ln && !cmpMatch(ln, h.num_boxes || 0)) return false
    if (cs && !cmpMatch(cs, (h.cost_ms || 0) / 1000)) return false
    if (tx && !(h.display_text || '').toLowerCase().includes(tx)) return false
    if (st || en) {
      const day = fmtTime(h.created_at).slice(0, 10) // YYYY-MM-DD，字符串比较即日期比较
      if (st && day < st) return false
      if (en && day > en) return false
    }
    return true
  })
})

function viewRecord(id) {
  router.push({ path: '/recognize', query: { record: id } })
}

onMounted(load)
onActivated(load)
</script>

<template>
  <div class="page dash-page">
  <div v-if="loadErr" class="card"><div class="card-body"><div class="empty">看板加载失败：{{ loadErr }}</div></div></div>

  <template v-if="d">
    <!-- 统计卡片 -->
    <div class="stat-row dash-stats">
      <div v-for="s in statCards" :key="s.k" class="stat-card">
        <div class="sic" :class="s.cls">
          <svg v-if="s.cls === 'blue'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7V5a2 2 0 0 1 2-2h2"/><path d="M17 3h2a2 2 0 0 1 2 2v2"/><path d="M21 17v2a2 2 0 0 1-2 2h-2"/><path d="M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M7 8h8"/><path d="M7 12h11"/><path d="M7 16h6"/></svg>
          <svg v-else-if="s.cls === 'green'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
          <svg v-else-if="s.cls === 'violet'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7V5h16v2"/><path d="M12 5v14"/><path d="M9 19h6"/></svg>
          <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7a2 2 0 0 1 2-2h4l2 3h6a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2Z"/></svg>
        </div>
        <div>
          <div class="v">{{ s.v }}<span class="stat-sub"> {{ s.sub }}</span></div>
          <div class="k">{{ s.k }}</div>
        </div>
      </div>
    </div>

    <div class="dash-grid">
      <!-- 近7日识别量 -->
      <div class="card">
        <div class="card-head">
          <div class="card-title">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 3v16a2 2 0 0 0 2 2h16"/><path d="M7 15v-4"/><path d="M11 15V7"/><path d="M15 15v-6"/><path d="M19 15v-9"/></svg>
            近 7 日识别量
          </div>
          <div class="card-extra">
            <button class="btn sm" @click="router.push('/recognize')">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="M5 12h14"/></svg>
              开始识别
            </button>
          </div>
        </div>
        <div class="card-body">
          <div class="bar-chart">
            <div v-for="day in d.seven_days" :key="day.date" class="bar-col" :title="`${day.date}：${day.count} 次`">
              <span class="cnt">{{ day.count }}</span>
              <div class="bar" :style="{ height: Math.max(3, day.count / barMax * 100) + '%' }"></div>
              <span class="lbl">{{ day.date }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- 引擎与模型状态 -->
      <div class="card">
        <div class="card-head">
          <div class="card-title">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="5" width="14" height="14" rx="2"/><rect x="9" y="9" width="6" height="6"/><path d="M9 2v3"/><path d="M15 2v3"/><path d="M9 19v3"/><path d="M15 19v3"/><path d="M2 9h3"/><path d="M2 15h3"/><path d="M19 9h3"/><path d="M19 15h3"/></svg>
            引擎与模型
          </div>
        </div>
        <div class="card-body">
          <div class="dash-kv">
            <div class="k">识别引擎</div>
            <div class="v">
              <span class="badge" :class="d.engine === 'onnxruntime' ? 'green' : 'orange'">{{ d.engine }}</span>
            </div>
            <div class="k">当前生效版本</div>
            <div class="v"><span class="badge blue">PP-{{ (d.resolved_version || '').toUpperCase() }}</span></div>
            <div class="k">结果缓存</div>
            <div class="v">{{ d.cache_enabled ? '启用' : '关闭' }}</div>
            <div class="k">平均耗时</div>
            <div class="v">{{ d.avg_cost_ms > 0 ? (d.avg_cost_ms / 1000).toFixed(2) + ' 秒/次' : '-' }}</div>
          </div>
          <div class="ver-chips">
            <span v-for="v in d.versions" :key="v.version" class="ver-chip" :class="{ off: !v.ready }" :title="v.note">
              <b>{{ v.version.toUpperCase() }}</b>
              <span>{{ v.ready ? '就绪' : '未就绪' }}</span>
              <span v-if="v.ready" class="dict">{{ v.dict_size }}字</span>
            </span>
          </div>
        </div>
      </div>
    </div>

    <!-- 最近识别（占据剩余高度，表体内部滚动） -->
    <div class="card fill-card">
      <div class="card-head">
        <div class="card-title">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
          最近识别
        </div>
        <div class="card-extra">
          <button class="btn sm ghost" @click="load">刷新</button>
          <button class="btn sm ghost" @click="router.push('/history')">全部历史</button>
        </div>
      </div>
      <div class="card-body" style="padding:0">
        <!-- 列筛选工具条：字段与表格列顺序一致（前端过滤，最近记录集内匹配） -->
        <div class="filter-bar" style="padding:14px 18px 0;margin-bottom:10px">
          <input v-model="flt.name" type="text" placeholder="文件名">
          <select v-model="flt.version" class="w-sm"><option value="">全部版本</option><option>v6</option><option>v5</option><option>v4</option><option>mock</option></select>
          <input v-model="flt.lines" type="text" class="w-sm" placeholder="行数 如 ≥10">
          <input v-model="flt.cost" type="text" class="w-sm" placeholder="耗时秒 如 >0.5">
          <input v-model="flt.text" type="text" class="w-lg" placeholder="文本预览">
          <DateRangePicker v-model:start="flt.start" v-model:end="flt.end" placeholder="时间范围" />
        </div>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th style="width:56px">序号</th><th>文件名</th>
                <th style="width:70px">版本</th><th style="width:56px">行数</th><th style="width:70px">耗时</th>
                <th>文本预览</th><th style="width:140px">时间</th><th style="width:70px">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!d.recent || !d.recent.length">
                <td colspan="8"><div class="empty">暂无识别记录，<a style="color:var(--primary);cursor:pointer" @click="router.push('/recognize')">去识别</a></div></td>
              </tr>
              <tr v-else-if="!filteredRecent.length">
                <td colspan="8"><div class="empty">未找到匹配记录</div></td>
              </tr>
              <tr v-for="(h, i) in filteredRecent" v-else :key="h.id">
                <td class="idx-td">{{ i + 1 }}</td>
                <td class="name" :title="h.file_name">{{ h.file_name || '-' }}</td>
                <td><span class="badge blue">{{ h.version }}</span></td>
                <td>{{ h.num_boxes }}</td>
                <td class="time">{{ (h.cost_ms / 1000).toFixed(2) }}s</td>
                <td class="preview" :title="h.display_text">{{ h.display_text || '' }}</td>
                <td class="time">{{ fmtTime(h.created_at) }}</td>
                <td>
                  <button class="act-btn" title="查看" @click="viewRecord(h.id)">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </template>
  </div>
</template>
