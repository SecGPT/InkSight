<script setup>
import { computed } from 'vue'

const props = defineProps({
  total: { type: Number, default: 0 },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 15 },
  unit: { type: String, default: '条' },
})
const emit = defineEmits(['change'])

const sizes = [10, 15, 30, 50]
const totalPages = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))

// 页码按钮：总页数≤7全展示，否则首尾+当前±1，间隔用省略号
const pages = computed(() => {
  const tp = totalPages.value, cur = props.page
  if (tp <= 7) return Array.from({ length: tp }, (_, i) => i + 1)
  const set = [...new Set([1, 2, cur - 1, cur, cur + 1, tp - 1, tp].filter(p => p >= 1 && p <= tp))].sort((a, b) => a - b)
  const out = []
  let prev = 0
  for (const p of set) {
    if (p - prev > 1) out.push('…')
    out.push(p)
    prev = p
  }
  return out
})

function go(p) {
  if (p >= 1 && p <= totalPages.value && p !== props.page) emit('change', { page: p, pageSize: props.pageSize })
}
function onSize(e) {
  emit('change', { page: 1, pageSize: +e.target.value })
}
</script>

<template>
  <div class="pager">
    <span class="hint">共 {{ total }} {{ unit }}</span>
    <span class="sep"></span>
    <span class="pginfo">{{ page }} / {{ totalPages }} 页</span>
    <span class="hint">每页</span>
    <select :value="pageSize" @change="onSize">
      <option v-for="s in sizes" :key="s" :value="s">{{ s }}</option>
    </select>
    <button class="pgbtn" :disabled="page <= 1" @click="go(page - 1)">‹</button>
    <template v-for="(p, i) in pages" :key="i">
      <span v-if="p === '…'" class="pgdots">…</span>
      <button v-else class="pgbtn" :class="{ active: p === page }" @click="go(p)">{{ p }}</button>
    </template>
    <button class="pgbtn" :disabled="page >= totalPages" @click="go(page + 1)">›</button>
  </div>
</template>
