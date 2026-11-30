<script setup>
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'

// DateRangePicker 日期范围选择（双月日历，Element 风格交互）：
// 触发器显示 "起始 至 结束"；面板双月网格，先点起始再点结束（支持悬停预览区间），
// 选完自动收起；«/‹ 与 ›/» 翻年翻月；面板内可清空；外部点击关闭。
const props = defineProps({
  start: { type: String, default: '' }, // YYYY-MM-DD，空=未选
  end: { type: String, default: '' },
  placeholder: { type: String, default: '日期范围' },
})
const emit = defineEmits(['update:start', 'update:end'])

const open = ref(false)
const root = ref(null)
const anchor = ref(new Date()) // 左侧月首日锚点
const hoverDate = ref('')
let pickingStart = true

const fmt = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const today = fmt(new Date())
// 触发器文案三态：已选完整区间 / 只选了一端（另一端用 … 占位）/ 未选（回落 placeholder）
const label = computed(() => {
  if (props.start && props.end) return `${props.start} 至 ${props.end}`
  if (props.start) return `${props.start} 至 …`
  if (props.end) return `… 至 ${props.end}`
  return ''
})

// 月网格：6 周 × 7 天，前后月补位（周日=0 起排）
function monthCells(base) {
  const first = new Date(base.getFullYear(), base.getMonth(), 1)
  const cells = []
  for (let i = 0; i < 42; i++) {
    const d = new Date(first.getFullYear(), first.getMonth(), 1 - first.getDay() + i)
    cells.push({ date: fmt(d), day: d.getDate(), inMonth: d.getMonth() === base.getMonth() })
  }
  return cells
}
const leftCells = computed(() => monthCells(anchor.value))
const rightCells = computed(() => {
  const a = anchor.value
  return monthCells(new Date(a.getFullYear(), a.getMonth() + 1, 1))
})
const rightYearMonth = computed(() => {
  const r = new Date(anchor.value.getFullYear(), anchor.value.getMonth() + 1, 1)
  return `${r.getFullYear()} 年 ${r.getMonth() + 1} 月`
})

function shiftMonths(n) {
  const a = anchor.value
  anchor.value = new Date(a.getFullYear(), a.getMonth() + n, 1)
}
function shiftYears(n) {
  const a = anchor.value
  anchor.value = new Date(a.getFullYear() + n, a.getMonth(), 1)
}

function pick(date) {
  if (pickingStart) {
    emit('update:start', date)
    emit('update:end', '')
    pickingStart = false
    return
  }
  let s = props.start, e = date
  if (e < s) [s, e] = [e, s] // 反选自动交换
  emit('update:start', s)
  emit('update:end', e)
  pickingStart = true
  open.value = false
}
function clearRange() {
  emit('update:start', '')
  emit('update:end', '')
  pickingStart = true
  open.value = false
}

// 区间高亮：已选两端取两端区间；仅选起始时用悬停位预览
function inRange(date) {
  if (props.start && props.end) return date >= props.start && date <= props.end
  if (props.start && hoverDate.value) {
    const a = props.start <= hoverDate.value ? props.start : hoverDate.value
    const b = props.start <= hoverDate.value ? hoverDate.value : props.start
    return date >= a && date <= b
  }
  return false
}

// 打开时锚点落在已选范围所在月
watch(open, v => {
  if (!v) return
  pickingStart = true
  hoverDate.value = ''
  const base = props.start || props.end
  anchor.value = base
    ? new Date(Number(base.slice(0, 4)), Number(base.slice(5, 7)) - 1, 1)
    : new Date()
})

// 外部点击关闭
const onDocClick = e => { if (open.value && root.value && !root.value.contains(e.target)) open.value = false }
onMounted(() => document.addEventListener('mousedown', onDocClick))
onBeforeUnmount(() => document.removeEventListener('mousedown', onDocClick))
</script>

<template>
  <div ref="root" class="drp">
    <button type="button" class="drp-trigger" :class="{ active: !!label }" @click="open = !open">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="17" rx="2"/><path d="M8 2v4"/><path d="M16 2v4"/><path d="M3 10h18"/></svg>
      <span>{{ label || placeholder }}</span>
    </button>
    <div v-if="open" class="drp-panel">
      <div class="drp-months">
        <div class="drp-cal">
          <div class="drp-nav">
            <button type="button" @click="shiftYears(-1)">«</button>
            <button type="button" @click="shiftMonths(-1)">‹</button>
            <span>{{ anchor.getFullYear() }} 年 {{ anchor.getMonth() + 1 }} 月</span>
          </div>
          <div class="drp-grid">
            <span v-for="w in ['日','一','二','三','四','五','六']" :key="'lw'+w" class="drp-wk">{{ w }}</span>
            <button v-for="c in leftCells" :key="'l' + c.date" type="button" class="drp-day"
              :class="{ out: !c.inMonth, inr: inRange(c.date), mark: c.date === start || c.date === end, today: c.date === today }"
              @click="pick(c.date)" @mouseenter="hoverDate = c.date">{{ c.day }}</button>
          </div>
        </div>
        <div class="drp-cal">
          <div class="drp-nav">
            <span>{{ rightYearMonth }}</span>
            <button type="button" @click="shiftMonths(1)">›</button>
            <button type="button" @click="shiftYears(1)">»</button>
          </div>
          <div class="drp-grid">
            <span v-for="w in ['日','一','二','三','四','五','六']" :key="'rw'+w" class="drp-wk">{{ w }}</span>
            <button v-for="c in rightCells" :key="'r' + c.date" type="button" class="drp-day"
              :class="{ out: !c.inMonth, inr: inRange(c.date), mark: c.date === start || c.date === end, today: c.date === today }"
              @click="pick(c.date)" @mouseenter="hoverDate = c.date">{{ c.day }}</button>
          </div>
        </div>
      </div>
      <div class="drp-foot">
        <span class="hint">{{ start && !end ? '请选择结束日期' : '选择日期范围' }}</span>
        <button type="button" class="btn sm ghost" @click="clearRange">清空</button>
      </div>
    </div>
  </div>
</template>
