<script setup>
import { watch, onBeforeUnmount } from 'vue'

const props = defineProps({
  show: Boolean,
  title: String,
  okText: { type: String, default: '确定' },
  danger: Boolean,
})
const emit = defineEmits(['ok', 'close'])

const onKey = e => { if (e.key === 'Escape') emit('close') }
watch(() => props.show, v => {
  if (v) document.addEventListener('keydown', onKey)
  else document.removeEventListener('keydown', onKey)
})
onBeforeUnmount(() => document.removeEventListener('keydown', onKey))
</script>

<template>
  <teleport to="body">
    <div v-if="show" class="modal-mask" @click.self="emit('close')">
      <div class="modal">
        <div class="modal-head">
          <span>{{ title }}</span>
          <button class="modal-x" @click="emit('close')">×</button>
        </div>
        <div class="modal-body"><slot /></div>
        <div class="modal-foot">
          <button class="btn ghost" @click="emit('close')">取消</button>
          <button class="btn" :class="{ danger }" @click="emit('ok')">{{ okText }}</button>
        </div>
      </div>
    </div>
  </teleport>
</template>
