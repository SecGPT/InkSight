<script setup>
import { ref, watch, onBeforeUnmount } from 'vue'

// Drawer 右侧抽屉：轻量详情/列表场景（区别于居中 Modal 的确认/表单场景）。
// 支持左缘拖拽自由调宽（el-drawer resizable 风格交互），双击把手复位默认宽。
const props = defineProps({
  show: Boolean,
  title: String,
  width: { type: Number, default: 500 }, // 默认宽度 px
  min: { type: Number, default: 320 },   // 拖拽下限 px
})
const emit = defineEmits(['close', 'resize-end'])

const curWidth = ref(props.width)

// 拖拽调宽：向左拖增宽；监听挂 document（拖出把手区域仍持续跟随）
let startX = 0, startW = 0, dragging = false
function onResizeStart(e) {
  e.preventDefault()
  startX = e.clientX
  startW = curWidth.value
  dragging = true
  document.addEventListener('mousemove', onResizing)
  document.addEventListener('mouseup', onResizeEnd)
}
function onResizing(e) {
  const maxPx = Math.max(props.min, Math.floor(window.innerWidth * 0.9))
  curWidth.value = Math.min(maxPx, Math.max(props.min, startW + (startX - e.clientX)))
}
function onResizeEnd() {
  if (!dragging) return
  dragging = false
  document.removeEventListener('mousemove', onResizing)
  document.removeEventListener('mouseup', onResizeEnd)
  emit('resize-end', curWidth.value)
}
function resetWidth() { curWidth.value = props.width }

const onKey = e => { if (e.key === 'Escape') emit('close') }
watch(() => props.show, v => {
  if (v) document.addEventListener('keydown', onKey)
  else document.removeEventListener('keydown', onKey)
})
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKey)
  onResizeEnd()
})
</script>

<template>
  <teleport to="body">
    <div v-if="show" class="drawer-mask" :class="{ dragging }" @click.self="emit('close')">
      <div class="drawer" :style="{ width: curWidth + 'px' }">
        <div class="drawer-resizer" title="拖拽调宽 · 双击复位" @mousedown="onResizeStart" @dblclick="resetWidth"></div>
        <div class="drawer-head">
          <span>{{ title }}</span>
          <button class="modal-x" @click="emit('close')">×</button>
        </div>
        <div class="drawer-body"><slot /></div>
        <div class="drawer-foot">
          <button class="btn ghost" @click="emit('close')">关闭</button>
        </div>
      </div>
    </div>
  </teleport>
</template>
