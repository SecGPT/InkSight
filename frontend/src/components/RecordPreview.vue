<script setup>
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { apiState } from '../api'

// RecordPreview 识别记录图片预览（抽屉详情用）：原图/PDF页面图 + 可开关叠加层。
// 标注框画在 canvas（置信度着色）；行文字为 DOM 叠层（.rp-line 按 bbox 定位），
// 支持鼠标拖选复制（copy 事件按行规整换行，与识别页还原视图同源）。
// 文本型 PDF 无原图走提示卡。抽屉拖宽经 ResizeObserver 重排重绘。
const props = defineProps({ record: { type: Object, default: null } })

const wrap = ref(null), cvRef = ref(null), textRef = ref(null)
const showBoxes = ref(true), showText = ref(false)
const loading = ref(false), failed = ref(false)
let ctx = null, img = null, ro = null
const scale = ref(1), cvW = ref(0), cvH = ref(0)

const boxes = computed(() => props.record?.boxes || [])
// 整图转正角度（整图分析启用时后端已转正识别）：标注坐标在转正空间，预览需同向旋转
const rot = computed(() => props.record?.rotation || 0)
const single = computed(() => !boxes.value.some(b => b.page))
// 文本型PDF：行无 bbox 坐标（合成页场景），无原图可叠
const textOnly = computed(() => boxes.value.length > 0 &&
  (!boxes.value[0].bbox || (boxes.value[0].bbox[2] - boxes.value[0].bbox[0] === 0)))
const imgUrl = computed(() => {
  if (!props.record || textOnly.value) return ''
  const f = props.record.file_id
  return single.value
    ? `${apiState.base}/v1/inksight/files/${f}/image`
    : `${apiState.base}/v1/inksight/files/${f}/page/1/image`
})

// 行文字 DOM 叠层：位置/字号/旋转与 bbox 一致（识别页还原视图同款换算）
const offCtx = document.createElement('canvas').getContext('2d')
const reconFont = px => `${px}px -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif`
const pageLines = computed(() => {
  const out = []
  const s = scale.value
  for (const b of boxes.value) {
    if (!single.value && (b.page || 1) !== 1) continue
    if (!b.box || !b.text) continue
    const p0 = b.box[0], p1 = b.box[1], p3 = b.box[3]
    const wTop = Math.hypot((p1[0] - p0[0]) * s, (p1[1] - p0[1]) * s)
    const hL = Math.hypot((p3[0] - p0[0]) * s, (p3[1] - p0[1]) * s)
    let fontPx = Math.max(7.5, hL * 0.82)
    offCtx.font = reconFont(fontPx)
    const tw = offCtx.measureText(b.text).width
    if (tw > wTop && tw > 0) fontPx = Math.max(7.5, fontPx * wTop / tw) // 超宽自适应缩小
    const ang = Math.atan2((p1[1] - p0[1]) * s, (p1[0] - p0[0]) * s) * 180 / Math.PI
    out.push({ text: b.text, low: (b.score || 1) < 0.75, left: p0[0] * s, top: p0[1] * s + (hL - fontPx * 1.05) / 2, fontPx, ang })
  }
  return out
})
function lineStyle(l) {
  return { left: l.left + 'px', top: l.top + 'px', fontSize: l.fontPx + 'px', transform: `rotate(${l.ang}deg)` }
}

function scoreColor(s) { return s >= 0.9 ? '#16a34a' : s >= 0.75 ? '#ea580c' : '#dc2626' }

// 载入图像（换记录时重载）；fit/paint 分离，拖宽后仅重排重绘（图像已在内存）
async function load() {
  failed.value = false
  if (!imgUrl.value) return
  loading.value = true
  img = new Image()
  img.src = imgUrl.value
  try {
    await new Promise((ok, err) => { img.onload = ok; img.onerror = err })
    await nextTick()
    fit(); paint()
  } catch (e) { failed.value = true } finally { loading.value = false }
}
function fit() {
  if (!cvRef.value || !img || !wrap.value) return
  ctx = cvRef.value.getContext('2d')
  const maxW = wrap.value.clientWidth - 2
  // 转正 90°/270° 时画布宽高互换
  const rw = (rot.value === 90 || rot.value === 270) ? img.naturalHeight : img.naturalWidth
  const rh = (rot.value === 90 || rot.value === 270) ? img.naturalWidth : img.naturalHeight
  scale.value = Math.min(1, maxW / rw)
  cvW.value = Math.round(rw * scale.value)
  cvH.value = Math.round(rh * scale.value)
  cvRef.value.width = cvW.value
  cvRef.value.height = cvH.value
}
function paint() {
  if (!ctx || !img) return
  ctx.clearRect(0, 0, cvW.value, cvH.value)
  if (rot.value) {
    const dw = img.naturalWidth * scale.value, dh = img.naturalHeight * scale.value
    ctx.save()
    ctx.translate(cvW.value / 2, cvH.value / 2)
    ctx.rotate(rot.value * Math.PI / 180) // canvas 正角 = 顺时针，与后端转正方向一致
    ctx.drawImage(img, -dw / 2, -dh / 2, dw, dh)
    ctx.restore()
  } else {
    ctx.drawImage(img, 0, 0, cvW.value, cvH.value)
  }
  if (!showBoxes.value) return
  const s = scale.value
  for (const b of boxes.value) {
    if (!single.value && (b.page || 1) !== 1) continue // 预览只画第 1 页
    if (!b.bbox) continue
    const bb = b.bbox
    ctx.strokeStyle = scoreColor(b.score)
    ctx.lineWidth = 1.6
    ctx.strokeRect(bb[0] * s, bb[1] * s, (bb[2] - bb[0]) * s, (bb[3] - bb[1]) * s)
  }
}

/* 拖选复制：选中按行规整文本（单行保留局部选区，多行按行拼接换行） */
function onCopy(e) {
  const sel = window.getSelection()
  if (!sel || !sel.rangeCount || !sel.toString() || !textRef.value) return
  const node = sel.anchorNode
  const host = node ? (node.nodeType === 1 ? node : node.parentElement) : null
  if (!host || !textRef.value.contains(host)) return
  const lines = [...textRef.value.querySelectorAll('.rp-line')].filter(el => sel.containsNode(el, true))
  if (!lines.length) return
  const range = sel.getRangeAt(0)
  let text
  if (lines.length === 1 && lines[0].contains(range.startContainer) && lines[0].contains(range.endContainer)) {
    text = range.toString()
  } else {
    text = lines.map(el => el.textContent).join('\n')
  }
  e.clipboardData.setData('text/plain', text)
  e.preventDefault()
}

watch(showBoxes, paint)
watch(() => props.record, () => { showBoxes.value = true; showText.value = false; load() }, { immediate: true })

onMounted(() => {
  document.addEventListener('copy', onCopy)
  ro = new ResizeObserver(() => { if (img && !loading.value && !failed.value) { fit(); paint() } })
  if (wrap.value) ro.observe(wrap.value)
})
onBeforeUnmount(() => {
  document.removeEventListener('copy', onCopy)
  ro && ro.disconnect()
})
</script>

<template>
  <div>
    <div v-if="imgUrl" ref="wrap" class="rec-preview">
      <div v-if="loading" class="loading-row"><span class="spin"></span>图片加载中…</div>
      <div v-else-if="failed" class="empty" style="padding:16px 0">原图加载失败（可能已被清理）</div>
      <div v-else class="rp-stage" :style="{ width: cvW + 'px', height: cvH + 'px' }">
        <canvas ref="cvRef"></canvas>
        <div v-show="showText" ref="textRef" class="rp-text">
          <span v-for="(l, i) in pageLines" :key="i" class="rp-line" :class="{ low: l.low }"
            :style="lineStyle(l)">{{ l.text }}</span>
        </div>
      </div>
    </div>
    <div v-else-if="textOnly" class="text-mode-tip">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z"/><path d="M14 2v6h6"/><path d="M16 13H8"/><path d="M16 17H8"/><path d="M10 9H8"/></svg>
      <div>
        <b>文本型 PDF（数字版）</b>
        <div class="desc">结果取自文本层（非 OCR），无原始页面图像；文字内容见下方全文与行级结果。</div>
      </div>
    </div>
    <div v-if="imgUrl && !loading && !failed" class="legend" style="margin-top:8px">
      <span class="opt"><label class="switch"><input type="checkbox" v-model="showBoxes"><span class="slider"></span></label><b>标注框</b></span>
      <span class="opt"><label class="switch"><input type="checkbox" v-model="showText"><span class="slider"></span></label><b>行文字</b></span>
      <span class="hint">行文字开启后可鼠标拖选复制</span>
    </div>
  </div>
</template>
