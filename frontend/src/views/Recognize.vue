<script setup>
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { api, apiState, sha256Hex, describeErr } from '../api'
import { app, toast } from '../store'
import { fmtTime } from '../format'

const route = useRoute()

/* ---- 状态 ---- */
const cvRef = ref(null), reconRef = ref(null), fileInput = ref(null)
let ctx = null, curImage = null, busy = false, pageImgs = {} // page -> HTMLImageElement（PDF页面图缓存）
const curScale = ref(1), cvW = ref(0), cvH = ref(0)
const curLines = ref([]), hlIndex = ref(-1)
const hasImage = ref(false)
const pagesList = ref([]) // 多页文档（PDF）的页码列表；空=单图
const curPage = ref(1)
const fileId = ref(0)
// 模型版本选择器：初始取服务端默认设置；用户显式选择后作为本次会话覆盖
const selVersion = ref(app.defaultVersion || 'auto')
watch(() => app.defaultVersion, v => { selVersion.value = v || 'auto' })
const chkCls = ref(false), chkStream = ref(true)
const dzDrag = ref(false)
const cvDrag = ref(false) // 识别区拖拽悬停高亮（识别完成后仍可拖入新图）
const hashHint = ref('')
const progressOn = ref(false), progressPct = ref(0), progressText = ref('')
const curFromHistory = ref(false), bannerInfo = ref('')
const resVersion = ref(''), resCost = ref(''), resCached = ref(false)
const recRotation = ref(0), recClarity = ref(0) // 整图分析：转正角度 / 清晰度 P(clear)
const statChars = ref(0), statTime = ref('0'), statSize = ref('-')
const fullText = ref('')
const linesTip = ref('上传图片后按行展示识别结果')

const statLines = computed(() => curLines.value.length)
// 行级列表搜索：按行文本过滤（保留原始行号，三视图联动定位不受影响）
const lineKw = ref('')
const visibleLines = computed(() => {
  const k = lineKw.value.trim().toLowerCase()
  const pairs = curLines.value.map((l, i) => [l, i])
  if (!k) return pairs
  return pairs.filter(([l]) => (l.text || '').toLowerCase().includes(k))
})
const isMulti = computed(() => pagesList.value.length > 1)
// 文本型PDF：行来自文字层提取，无检测坐标（bbox为零）→ 不渲染标注/还原视图
// 文本型PDF标记：后端text_pdf/text_layer字段（新记录）；旧行无坐标兜底识别
const textPDFFlag = ref(false)
// 逐页尺寸（文本型PDF渲染合成页用）：page → {w,h}
const pageDims = ref({})
const textMode = computed(() => {
  if (textPDFFlag.value) return true
  const l = curLines.value[0]
  return !!l && (!l.bbox || (l.bbox[2] - l.bbox[0] === 0 && l.bbox[3] - l.bbox[1] === 0))
})
const pageOf = l => l.page || 1
// 当前页的行（全局索引保留，供三视图联动）
const curPageLines = computed(() => isMulti.value ? curLines.value.map((l, i) => [l, i]).filter(([l]) => pageOf(l) === curPage.value) : curLines.value.map((l, i) => [l, i]))
const offCtx = document.createElement('canvas').getContext('2d') // 字号测量
const reconFont = px => `${px}px -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif`

/* 右侧还原视图：识别文字按原文位置与字号排版（响应式渲染，可拖选复制） */
const reconLines = computed(() => {
  const out = []
  const s = curScale.value
  for (const [l, gi] of curPageLines.value) {
    if (!l.text) continue
    const p0 = l.box[0], p1 = l.box[1]
    const wTop = Math.hypot((p1[0] - p0[0]) * s, (p1[1] - p0[1]) * s)
    const hL = Math.hypot((l.box[3][0] - p0[0]) * s, (l.box[3][1] - p0[1]) * s)
    // 字号优先取PDF文本层的真实字号（比行高猜测可靠）；上限防密排重叠
    let fontPx = Math.max(7.5, Math.min(hL * 0.82, l.size ? l.size * s * 1.08 : hL * 0.82))
    offCtx.font = reconFont(fontPx)
    const tw = offCtx.measureText(l.text).width
    if (tw > wTop && tw > 0) fontPx = Math.max(7.5, fontPx * wTop / tw) // 超宽自适应缩小
    const ang = Math.atan2((p1[1] - p0[1]) * s, (p1[0] - p0[0]) * s) * 180 / Math.PI
    out.push({
      i: gi, text: l.text,
      left: p0[0] * s,
      top: p0[1] * s + (hL - fontPx * 1.05) / 2,
      fontPx, ang,
      low: l.score < 0.75,
    })
  }
  return out
})

/* ---- 上传 ---- */
function pickFile() { fileInput.value && fileInput.value.click() }
function onFileChange(e) { if (e.target.files[0]) handleFile(e.target.files[0]); e.target.value = '' }
function onDrop(e) { if (e.dataTransfer.files[0]) handleFile(e.dataTransfer.files[0]) }
// 识别区拖放：识别完成后拖入新文件直接开始下一次识别（复用 onDrop → handleFile）
function onCvDrop(e) { cvDrag.value = false; onDrop(e) }
// dragleave 在划过子元素时会误触发，用 relatedTarget 判断是否真正离开识别区
function onCvDragLeave(e) {
  if (!e.relatedTarget || !e.currentTarget.contains(e.relatedTarget)) cvDrag.value = false
}
// 文档级兜底：文件拖到投放区之外时阻止浏览器默认行为（整页跳转打开文件）
const onDocDragOver = e => e.preventDefault()
const onDocDrop = e => e.preventDefault()
const onPaste = e => {
  if (route.path !== '/recognize') return
  for (const it of e.clipboardData.items) {
    if (it.type.startsWith('image/')) { handleFile(it.getAsFile()); return }
  }
}

async function handleFile(file) {
  if (busy) return toast('正在识别中，请稍候', true)
  if (file.size > 20 * 1048576) return toast('文件超过20MB限制', true)
  busy = true
  curFromHistory.value = false
  try {
    const buf = await file.arrayBuffer()
    // 秒传预检
    let hash = null
    try { hash = await sha256Hex(buf) } catch (e) {}
    if (hash) {
      try { await api(`/v1/inksight/files/by-hash/${hash}`); hashHint.value = '✓ 服务器已有此文件（秒传）' }
      catch (e) { hashHint.value = '' }
    }
    // PDF不做本地预览（浏览器<img>不解码PDF），页面图在识别完成后按file_id逐页加载
    const isPdf = file.type === 'application/pdf' || /\.pdf$/i.test(file.name || '')
    if (isPdf) {
      curImage = null
    } else {
      curImage = new Image()
      curImage.src = URL.createObjectURL(new Blob([buf], { type: file.type }))
      await new Promise((ok, err) => { curImage.onload = ok; curImage.onerror = err })
    }
    hasImage.value = true
    resetResult()
    await nextTick()
    if (!isPdf) drawImage()
    const fd = new FormData()
    fd.append('file', file, file.name || 'paste.png')
    fd.append('version', selVersion.value)
    if (chkCls.value) fd.append('enable_cls', '1')
    if (chkStream.value) await recognizeStream(fd)
    else await recognizeSync(fd)
  } catch (e) {
    toast(describeErr(e), true)
  } finally { busy = false }
}

/* ---- 识别（同步 / SSE 流式） ---- */
async function recognizeSync(fd) {
  const r = await api('/v1/inksight/ocr', { method: 'POST', body: fd })
  applyResult(r.payload)
}

async function recognizeStream(fd) {
  progressOn.value = true
  progressPct.value = 0
  progressText.value = '连接中…'
  try {
    const res = await fetch(apiState.base + '/v1/inksight/ocr/stream', { method: 'POST', body: fd })
    if (!res.ok || !res.body) {
      // 透传后端错误文案（如PDF文本层无法解码的具体原因与建议）
      let msg = '流式请求失败 HTTP ' + res.status
      try { const j = await res.json(); if (j && j.message) msg = j.message } catch (e) {}
      throw new Error(msg)
    }
    const reader = res.body.getReader(), dec = new TextDecoder()
    let buf = '', done = false, count = 0
    const handle = (ev, dataStr) => {
      let d; try { d = JSON.parse(dataStr) } catch (e) { return }
      if (ev === 'start') {
        resVersion.value = 'PP-' + (d.version || '').toUpperCase()
      } else if (ev === 'page') {
        // PDF逐页推送：页码列表随流增长（页面图像待done后按file_id加载）
        if (!pagesList.value.includes(d.page)) pagesList.value = [...pagesList.value, d.page].sort((a, b) => a - b)
        if (d.width) pageDims.value = { ...pageDims.value, [d.page]: { w: d.width, h: d.height } }
        progressText.value = `流式识别中 · 第 ${d.page} 页`
      } else if (ev === 'line') {
        count++
        curLines.value.push(d)
        progressPct.value = Math.min(95, count * 4)
        progressText.value = isMulti.value ? `流式识别中 · 第 ${pageOf(d)} 页 · 已识别 ${count} 行` : `流式识别中 · 已识别 ${count} 行`
        drawBoxes()
        statChars.value = curLines.value.reduce((s, l) => s + l.text.length, 0)
        fullText.value = buildText(curLines.value)
      } else if (ev === 'done') {
        applyResult(d)
        done = true
      } else if (ev === 'error') {
        throw new Error(d.message || '识别失败')
      }
    }
    while (true) {
      const { value, done: rd } = await reader.read()
      if (rd) break
      buf += dec.decode(value, { stream: true })
      let idx
      while ((idx = buf.indexOf('\n\n')) >= 0) {
        const block = buf.slice(0, idx); buf = buf.slice(idx + 2)
        const evM = block.match(/^event: (.+)$/m), dM = block.match(/^data: (.+)$/m)
        if (evM && dM) handle(evM[1].trim(), dM[1])
      }
    }
    if (!done) throw new Error('连接中断')
  } finally {
    progressOn.value = false
  }
}

function buildText(lines) {
  const rows = [] // 行按（页,行号）聚合，避免多页行号冲突
  for (const l of lines) {
    const k = pageOf(l) * 100000 + (l.line || 0)
    ;(rows[k] = rows[k] || []).push(l)
  }
  return rows.filter(Boolean).map(r => r.map(x => x.text).join(' ')).join('\n')
}

function resetResult() {
  curLines.value = []; hlIndex.value = -1
  pagesList.value = []; curPage.value = 1; pageImgs = {}
  linesTip.value = '识别中…'
  lineKw.value = ''
  fullText.value = ''
  resVersion.value = ''; resCost.value = ''
  resCached.value = false
  recRotation.value = 0; recClarity.value = 0
  statChars.value = 0; statTime.value = '0'
  statSize.value = curImage ? `${curImage.naturalWidth}×${curImage.naturalHeight}` : '-'
}

function applyResult(d) {
  curLines.value = d.lines || []
  hlIndex.value = -1
  linesTip.value = curLines.value.length ? '' : '未识别到文本'
  // 页码列表：优先接口pages，退化取行内page
  let ps = (d.pages && d.pages.length > 1) ? d.pages.map(p => p.page) : [...new Set(curLines.value.map(pageOf))]
  ps = ps.sort((a, b) => a - b)
  pagesList.value = ps.length > 1 ? ps : []
  curPage.value = 1
  if (d.file_id) fileId.value = d.file_id
  textPDFFlag.value = !!(d.text_pdf || d.text_layer)
  const dims = {}
  for (const pi of (d.pages || [])) if (pi.width) dims[pi.page] = { w: pi.width, h: pi.height }
  pageDims.value = dims
  if (isMulti.value && !textMode.value) ensurePageImg(1)
  nextTick(() => { drawImage(); drawBoxes() })
  resVersion.value = 'PP-' + (d.version || '').toUpperCase()
  resCost.value = d.cost_time != null ? d.cost_time.toFixed(2) + 's' : ''
  resCached.value = !!d.cached
  // 整图分析：行坐标与 width/height 均为转正后空间，绘制需同向旋转画布
  recRotation.value = d.rotation || 0
  recClarity.value = d.clarity || 0
  statChars.value = (d.text || '').replace(/\n/g, '').length
  statSize.value = isMulti.value ? `${pagesList.value.length} 页` : `${d.width}×${d.height}`
  statTime.value = d.cost_time != null ? (+d.cost_time).toFixed(2) : '0'
  fullText.value = d.text || ''
}

/* ---- 三视图联动 ---- */
function highlight(i) {
  hlIndex.value = (i === hlIndex.value) ? -1 : i
  drawBoxes()
  const el = document.querySelector(`.line-item[data-i="${hlIndex.value}"]`)
  if (el) el.scrollIntoView({ block: 'nearest' })
}

// 当前页用于绘制的图像：单图=上传blob，多页=按file_id加载的页面图
function currentPageImage() {
  if (!isMulti.value) return curImage
  const im = pageImgs[curPage.value]
  return im && im.complete && im.naturalWidth > 0 ? im : null
}
// 懒加载PDF第p页图像（加载完成后自动重绘）
function ensurePageImg(p) {
  if (pageImgs[p] || !fileId.value) return
  const im = new Image()
  im.onload = () => { if (curPage.value === p) { drawImage(); drawBoxes() } }
  im.src = `${apiState.base}/v1/inksight/files/${fileId.value}/page/${p}/image`
  pageImgs[p] = im
}
function switchPage(p) {
  if (p === curPage.value) return
  curPage.value = p
  hlIndex.value = -1
  if (!textMode.value) ensurePageImg(p) // 文本型无页面图
  nextTick(() => { drawImage(); drawBoxes() })
}

function drawImage() {
  if (!cvRef.value) return
  if (textMode.value) {
    // 文本型PDF：无原始页面图像，按MediaBox尺寸绘制合成白页
    const dims = pageDims.value[curPage.value] || { w: 595, h: 842 }
    const maxW = (cvRef.value.parentElement.clientWidth || 420) - 2
    curScale.value = Math.min(1, maxW / dims.w)
    cvW.value = Math.round(dims.w * curScale.value)
    cvH.value = Math.round(dims.h * curScale.value)
    cvRef.value.width = cvW.value
    cvRef.value.height = cvH.value
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, cvW.value, cvH.value)
    return
  }
  const img = currentPageImage()
  if (!img) return
  // 整图转正：行坐标在后端已转正的空间，原图绘制需同向旋转（画布尺寸取转正后宽高）
  const rot = recRotation.value
  const rw = (rot === 90 || rot === 270) ? img.naturalHeight : img.naturalWidth
  const rh = (rot === 90 || rot === 270) ? img.naturalWidth : img.naturalHeight
  // 左右视图同尺寸并列（标注图 + 文字还原），缩放比例一致便于比对
  const maxW = (cvRef.value.parentElement.clientWidth || 420) - 2
  curScale.value = Math.min(1, maxW / rw)
  cvW.value = Math.round(rw * curScale.value)
  cvH.value = Math.round(rh * curScale.value)
  cvRef.value.width = cvW.value
  cvRef.value.height = cvH.value
  if (rot) {
    const dw = img.naturalWidth * curScale.value, dh = img.naturalHeight * curScale.value
    ctx.save()
    ctx.translate(cvW.value / 2, cvH.value / 2)
    ctx.rotate(rot * Math.PI / 180) // canvas 正角 = 顺时针，与后端转正方向一致
    ctx.drawImage(img, -dw / 2, -dh / 2, dw, dh)
    ctx.restore()
  } else {
    ctx.drawImage(img, 0, 0, cvW.value, cvH.value)
  }
}

function drawBoxes() {
  if (!ctx || !cvRef.value) return
  drawImage()
  if (!textMode.value && !currentPageImage()) return
  const s = curScale.value
  curLines.value.forEach((l, i) => {
    if (isMulti.value && pageOf(l) !== curPage.value) return // 只画当前页
    const bb = l.bbox
    const x = bb[0] * s, y = bb[1] * s, w = (bb[2] - bb[0]) * s, h = (bb[3] - bb[1]) * s
    const color = textMode.value ? '#16a34a' : l.score >= 0.9 ? '#16a34a' : l.score >= 0.75 ? '#ea580c' : '#dc2626'
    ctx.strokeStyle = color
    ctx.lineWidth = i === hlIndex.value ? 3.5 : 1.8
    if (i === hlIndex.value) { ctx.fillStyle = 'rgba(37,99,235,0.12)'; ctx.fillRect(x, y, w, h) }
    ctx.strokeRect(x, y, w, h)
    // 文本型PDF：合成页无原图，把行文字按原字号画入框内（左右视图等价可读）
    if (textMode.value && l.text) {
      const fs = Math.max(6.5, h * 0.72)
      ctx.fillStyle = '#1e293b'
      ctx.font = `${fs}px -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif`
      ctx.textBaseline = 'top'
      ctx.fillText(l.text, x + 1.5, y + (h - fs) / 2 + 0.5, Math.max(4, w - 3))
    }
  })
}

// 画布/还原视图点击按坐标定位到对应文本行
const locateByPoint = (el, e) => {
  const r = el.getBoundingClientRect()
  const x = (e.clientX - r.left) / curScale.value, y = (e.clientY - r.top) / curScale.value
  for (let i = 0; i < curLines.value.length; i++) {
    const l = curLines.value[i]
    if (isMulti.value && pageOf(l) !== curPage.value) continue
    const b = l.bbox
    if (x >= b[0] && x <= b[2] && y >= b[1] && y <= b[3]) return highlight(i)
  }
}
function onCvClick(e) { locateByPoint(cvRef.value, e) }
function onReconPaneClick(e) {
  if (window.getSelection().toString()) return // 拖选复制时不高亮
  locateByPoint(reconRef.value, e)
}
function onTrLineClick(i) {
  if (window.getSelection().toString()) return // 纯点击（无选区）才定位高亮
  highlight(i)
}
// 行列表点击：跨页行先切页再联动
function onLineItemClick(i) {
  const l = curLines.value[i]
  if (isMulti.value && l && pageOf(l) !== curPage.value) switchPage(pageOf(l))
  highlight(i)
}

/* ---- 拖选复制（还原视图内选区按行重建文本） ---- */
function reconSelectionText() {
  const sel = window.getSelection()
  if (!sel.rangeCount) return ''
  const range = sel.getRangeAt(0)
  const lines = [...reconRef.value.querySelectorAll('.tr-line')]
    .filter(el => sel.containsNode(el, true))
  if (!lines.length) return sel.toString()
  if (lines.length === 1) {
    const el = lines[0]
    if (el.contains(range.startContainer) && el.contains(range.endContainer)) return range.toString()
    return el.textContent
  }
  const parts = lines.map((el, idx) => {
    if (idx === 0 && el.contains(range.startContainer)) {
      const r = document.createRange()
      r.setStart(range.startContainer, range.startOffset)
      r.setEnd(el, el.childNodes.length)
      return r.toString()
    }
    if (idx === lines.length - 1 && el.contains(range.endContainer)) {
      const r = document.createRange()
      r.setStart(el, 0)
      r.setEnd(range.endContainer, range.endOffset)
      return r.toString()
    }
    return el.textContent
  })
  return parts.join('\n')
}

// 拦截复制：还原视图内的选择 → 按行规整后写入剪贴板
const onCopy = e => {
  const sel = window.getSelection()
  if (!sel || !sel.rangeCount || !sel.toString()) return
  const node = sel.anchorNode
  const host = node ? (node.nodeType === 1 ? node : node.parentElement) : null
  if (!host || !reconRef.value.contains(host)) return
  e.clipboardData.setData('text/plain', reconSelectionText())
  e.preventDefault()
}

// 选中文字后浮出"复制选中"按钮
let selBtn = null
const onSelectionChange = () => {
  const sel = window.getSelection()
  if (!sel || !sel.rangeCount || !sel.toString() || !selBtn) { if (selBtn) selBtn.style.display = 'none'; return }
  const node = sel.anchorNode
  const host = node ? (node.nodeType === 1 ? node : node.parentElement) : null
  if (!host || !reconRef.value || !reconRef.value.contains(host)) { selBtn.style.display = 'none'; return }
  const rect = sel.getRangeAt(0).getBoundingClientRect()
  selBtn.style.display = 'inline-flex'
  selBtn.style.left = Math.min(window.innerWidth - 130, Math.max(8, rect.left)) + 'px'
  selBtn.style.top = Math.max(8, rect.top - 36) + 'px'
}
const onSelBtnDown = e => { if (e.target !== selBtn) selBtn.style.display = 'none' }
const onSelBtnClick = async () => {
  const text = reconSelectionText()
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    toast(`已复制 ${text.length} 字`)
  } catch (err) {
    toast('复制失败，请用 Ctrl+C', true)
  }
  selBtn.style.display = 'none'
}

/* ---- 复位 / 清空 ---- */
function resetRecognize() {
  curImage = null; curLines.value = []; hlIndex.value = -1; curFromHistory.value = false
  hasImage.value = false
  pagesList.value = []; curPage.value = 1; pageImgs = {}; fileId.value = 0
  textPDFFlag.value = false; pageDims.value = {}
  lineKw.value = ''
  hashHint.value = ''
  bannerInfo.value = ''
  linesTip.value = '上传图片后按行展示识别结果'
  resVersion.value = ''; resCost.value = ''; resCached.value = false
  statChars.value = 0; statTime.value = '0'; statSize.value = '-'
  fullText.value = ''
  progressOn.value = false
}

function doCopyAll() {
  navigator.clipboard.writeText(fullText.value).then(() => toast('已复制到剪贴板'))
}
function doDownload() {
  const blob = new Blob([fullText.value], { type: 'text/plain;charset=utf-8' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob); a.download = 'ocr_result.txt'; a.click()
}

/* ---- 历史记录查看（由路由 ?record=id 触发） ---- */
async function loadRecord(id) {
  const r = await api(`/v1/inksight/history/${id}`)
  const h = r.payload
  fileId.value = h.file_id
  // 文本型PDF记录（行无坐标）：不加载任何页面图
  const boxes = h.boxes || []
  const isTextRec = boxes.length > 0 && (!boxes[0].bbox || (boxes[0].bbox[2] - boxes[0].bbox[0] === 0))
  // PDF等多页记录：页面图按页接口加载；单图记录走原图接口
  const single = !boxes.some(b => b.page)
  if (isTextRec) {
    curImage = null
  } else if (single) {
    curImage = new Image()
    curImage.src = `${apiState.base}/v1/inksight/files/${h.file_id}/image`
    try { await new Promise((ok, err) => { curImage.onload = ok; curImage.onerror = err }) }
    catch (e) { toast('原图加载失败', true) }
  } else {
    curImage = null
  }
  hasImage.value = true
  applyResult({ ...h, text: h.display_text, lines: h.boxes || [], cost_time: h.cost_ms / 1000, cached: false })
  // 标记历史查看态：显示横幅，点击"文字识别"导航可退出
  curFromHistory.value = true
  bannerInfo.value = `#${id} · 识别于 ${fmtTime(h.created_at)} · PP-${(h.version || '').toUpperCase()}`
}

watch(() => route.query.record, async id => {
  if (id == null) {
    // 从历史查看态回到纯"文字识别"时恢复新建识别状态（含重复点击当前导航）
    if (curFromHistory.value) resetRecognize()
    return
  }
  try { await loadRecord(+id) } catch (e) { toast(describeErr(e), true) }
}, { immediate: true })

/* ---- 生命周期 ---- */
const onResize = () => { if (currentPageImage() || textMode.value) drawBoxes() }

onMounted(() => {
  ctx = cvRef.value.getContext('2d')
  document.addEventListener('paste', onPaste)
  document.addEventListener('copy', onCopy)
  document.addEventListener('selectionchange', onSelectionChange)
  document.addEventListener('mousedown', onSelBtnDown)
  document.addEventListener('dragover', onDocDragOver)
  document.addEventListener('drop', onDocDrop)
  window.addEventListener('resize', onResize)
  // 浮动"复制选中"按钮
  selBtn = document.createElement('button')
  selBtn.className = 'btn sm sel-copy-btn'
  selBtn.textContent = '📋 复制选中'
  selBtn.style.display = 'none'
  selBtn.addEventListener('click', onSelBtnClick)
  document.body.appendChild(selBtn)
})
onBeforeUnmount(() => {
  document.removeEventListener('paste', onPaste)
  document.removeEventListener('copy', onCopy)
  document.removeEventListener('selectionchange', onSelectionChange)
  document.removeEventListener('mousedown', onSelBtnDown)
  document.removeEventListener('dragover', onDocDragOver)
  document.removeEventListener('drop', onDocDrop)
  window.removeEventListener('resize', onResize)
  if (selBtn) { selBtn.remove(); selBtn = null }
})

function scoreCls(score) { return score >= 0.9 ? 'ok' : score >= 0.75 ? 'mid' : 'low' }
</script>

<template>
  <div class="page rec-page">
    <!-- 历史查看横幅 -->
    <div class="hist-banner" :class="{ show: curFromHistory }">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>
      <span>正在查看历史记录 <b>{{ bannerInfo }}</b>（只读，重新识别请点击右侧按钮）</span>
      <button class="btn sm" @click="resetRecognize">＋ 开始新识别</button>
    </div>

    <!-- 识别卡片 -->
    <div class="card">
      <div class="card-head">
        <div class="card-title">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7V5a2 2 0 0 1 2-2h2"/><path d="M17 3h2a2 2 0 0 1 2 2v2"/><path d="M21 17v2a2 2 0 0 1-2 2h-2"/><path d="M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M7 8h8"/><path d="M7 12h11"/><path d="M7 16h6"/></svg>
          图片识别
        </div>
        <div class="card-extra">
          <span class="opt"><b>模型版本</b>
            <select v-model="selVersion">
              <option value="auto">自动 (v6 &gt; v5 &gt; v4)</option>
              <option value="v6">PP-OCRv6</option>
              <option value="v5">PP-OCRv5</option>
              <option value="v4">PP-OCRv4</option>
            </select>
          </span>
          <span class="opt"><label class="switch"><input type="checkbox" v-model="chkCls"><span class="slider"></span></label>180°校正</span>
          <span class="opt"><label class="switch"><input type="checkbox" v-model="chkStream"><span class="slider"></span></label>流式输出</span>
          <button class="btn ghost sm" @click="pickFile">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 16V6"/><path d="m7 10 5-5 5 5"/><path d="M5 20h14"/></svg>
            更换图片
          </button>
        </div>
      </div>
      <div class="card-body">
        <div v-if="!hasImage" class="dropzone" :class="{ drag: dzDrag }" @click="pickFile"
          @dragover.prevent="dzDrag = true" @dragleave="dzDrag = false" @drop.prevent="onDrop">
          <div class="dz-icon"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 16V6"/><path d="m7 10 5-5 5 5"/><path d="M4 20h16"/></svg></div>
          <div class="t1">点击选择 / 拖拽图片到此处 / Ctrl+V 粘贴</div>
          <div class="t2">支持 PNG / JPG / BMP / WEBP / TIFF / GIF / PDF（图片型/扫描型）<br>PDF 逐页提取图像后OCR，单文件 ≤ 20MB · 相同文件自动秒传</div>
        </div>

        <div v-show="hasImage" class="canvas-wrap" :class="{ 'drag-over': cvDrag }"
          @dragover.prevent="cvDrag = true" @dragleave="onCvDragLeave" @drop.prevent="onCvDrop">
          <!-- 文本型PDF：直接提取文字层，无标注比对 -->
          <div v-if="textMode" class="text-mode-tip">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z"/><path d="M14 2v6h6"/><path d="M16 13H8"/><path d="M16 17H8"/><path d="M10 9H8"/></svg>
            <div>
              <b>文本型 PDF（数字版）</b>
              <div class="desc">文字取自文本层（非 OCR，毫秒级、无损），并按原始版式坐标还原；左侧为合成标注页（无原图）。</div>
            </div>
          </div>
          <!-- PDF多页：页码切换 -->
          <div v-if="isMulti" class="page-tabs">
            <button v-for="p in pagesList" :key="p" class="page-tab" :class="{ active: p === curPage }" @click="switchPage(p)">第 {{ p }} 页</button>
            <span class="hint" style="margin-left:auto;align-self:center">共 {{ pagesList.length }} 页</span>
          </div>
          <div class="compare-grid">
            <div class="compare-pane">
              <div class="pane-head">识别标注<span class="pane-sub">{{ textMode ? '合成页面 · 点击定位行' : '点击方框定位行' }}</span></div>
              <canvas ref="cvRef" @click="onCvClick"></canvas>
            </div>
            <div class="compare-pane">
              <div class="pane-head">识别文字还原<span class="pane-sub">可拖选复制</span></div>
              <div ref="reconRef" class="text-recon" :style="{ width: cvW + 'px', height: cvH + 'px' }" @click="onReconPaneClick">
                <div v-for="ln in reconLines" :key="ln.i" class="tr-line"
                  :class="{ low: ln.low, hl: ln.i === hlIndex }"
                  :style="{ left: ln.left + 'px', top: ln.top + 'px', fontSize: ln.fontPx + 'px', transform: `rotate(${ln.ang}deg)` }"
                  @click.stop="onTrLineClick(ln.i)">{{ ln.text }}</div>
              </div>
            </div>
          </div>
          <div v-if="!textMode" class="legend">
            <span><i style="background:#16a34a"></i>高置信度 (≥0.9)</span>
            <span><i style="background:#ea580c"></i>中 (≥0.75)</span>
            <span><i style="background:#dc2626"></i>低 (&lt;0.75)</span>
            <span>· 点击左侧方框、右侧文字或行列表可互相定位</span>
          </div>
          <div v-show="progressOn" class="progress-bar"><div class="fill" :style="{ width: progressPct + '%' }"></div></div>
          <div v-show="progressOn" class="progress-text"><span class="spin"></span>{{ progressText }}</div>
        </div>

        <input ref="fileInput" type="file" accept="image/png,image/jpeg,image/bmp,image/webp,image/tiff,image/gif,.pdf,application/pdf" style="display:none" @change="onFileChange">
        <div v-if="hashHint" class="hint" style="margin-top:10px">{{ hashHint }}</div>
      </div>
    </div>

    <!-- 结果区（空态单列铺满宽度；识别态双栏拉伸填充） -->
    <div class="work-grid" :class="{ single: !hasImage }">
      <div v-show="hasImage" class="card">
        <div class="card-head"><div class="card-title">识别结果</div></div>
        <div class="card-body">
          <div class="res-meta">
            <span v-if="resVersion" class="badge blue">{{ resVersion }}</span>
            <span v-if="resCost" class="badge gray">{{ resCost }}</span>
            <span v-if="resCached" class="badge green">缓存命中</span>
            <!-- 整图分析提示：识别前已自动转正 / 清晰度偏低 -->
            <span v-if="recRotation" class="badge amber" :title="'识别前已将原图顺时针转正，标注坐标与缩略图均为转正后画面'">已自动转正 {{ recRotation }}°</span>
            <span v-if="recClarity" class="badge" :class="recClarity < 0.45 ? 'orange' : 'gray'"
              :title="'清晰度模型评估的图片质量分（越高越清晰）'">清晰度 {{ Math.round(recClarity * 100) }}%</span>
          </div>
          <div class="stat-row">
            <div class="stat-card">
              <div class="sic blue"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16"/><path d="M4 12h11"/><path d="M4 18h14"/></svg></div>
              <div><div class="v">{{ statLines }}</div><div class="k">文本行</div></div>
            </div>
            <div class="stat-card">
              <div class="sic violet"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7V5h16v2"/><path d="M12 5v14"/><path d="M9 19h6"/></svg></div>
              <div><div class="v">{{ statChars }}</div><div class="k">字符数</div></div>
            </div>
            <div class="stat-card">
              <div class="sic green"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="13" r="8"/><path d="M12 9v4"/><path d="M10 2h4"/></svg></div>
              <div><div class="v">{{ statTime }}</div><div class="k">耗时（秒）</div></div>
            </div>
            <div class="stat-card">
              <div class="sic amber"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-4.35-4.35a1.5 1.5 0 0 0-2.12 0L5 20"/></svg></div>
              <div><div class="v">{{ statSize }}</div><div class="k">图片尺寸</div></div>
            </div>
          </div>
          <textarea v-model="fullText" class="fulltext" placeholder="识别文本将显示在这里"></textarea>
          <div style="display:flex;gap:8px;margin-top:12px">
            <button class="btn sm" @click="doCopyAll">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg>
              复制全文
            </button>
            <button class="btn sm ghost" @click="doDownload">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M5 21h14"/></svg>
              下载 TXT
            </button>
            <div class="sep"></div>
            <button class="btn sm ghost danger" @click="resetRecognize">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="m6 6 1 15h10l1-15"/></svg>
              清空
            </button>
            <button class="btn sm" @click="pickFile">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="M5 12h14"/></svg>
              识别新图片
            </button>
          </div>
        </div>
      </div>

      <div class="card">
      <div class="card-head">
        <div class="card-title">行级结果</div>
        <div class="card-extra">
          <div class="search-box">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>
            <input v-model="lineKw" type="text" placeholder="搜索行文本…">
          </div>
          <span class="badge gray">{{ lineKw.trim() ? `${visibleLines.length} / ${statLines} 行` : `${statLines} 行` }}</span>
        </div>
      </div>
      <div class="card-body" style="padding:0">
        <div class="lines-box">
          <div v-if="!curLines.length" class="empty">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7V5a2 2 0 0 1 2-2h2"/><path d="M17 3h2a2 2 0 0 1 2 2v2"/><path d="M21 17v2a2 2 0 0 1-2 2h-2"/><path d="M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M7 8h8"/><path d="M7 12h11"/><path d="M7 16h6"/></svg>
            <div>{{ linesTip }}</div>
          </div>
          <div v-else-if="!visibleLines.length" class="empty"><div>未找到匹配行</div></div>
          <div v-for="[l, i] in visibleLines" :key="i" class="line-item" :class="{ hl: i === hlIndex }" :data-i="i" @click="onLineItemClick(i)">
              <span v-if="isMulti" class="pg-tag">P{{ pageOf(l) }}</span>
              <span class="idx">{{ i + 1 }}</span>
              <span class="txt">{{ l.text }}</span>
              <span v-if="!textMode" class="sc" :class="scoreCls(l.score)">{{ (l.score * 100).toFixed(0) }}%</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
