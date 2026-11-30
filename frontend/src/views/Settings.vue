<script setup>
import { ref, onMounted } from 'vue'
import { api, apiState, setApiBase, describeErr } from '../api'
import { app, refreshEngine, toast } from '../store'
import { fmtSize } from '../format'

const defaultVersion = ref('auto'), enableCache = ref(false)
const apiBaseInput = ref(apiState.base)
const sysRows = ref([])
const loadErr = ref('')

async function load() {
  loadErr.value = ''
  try {
    const [s, si] = await Promise.all([api('/v1/inksight/settings'), api('/v1/inksight/system-info')])
    defaultVersion.value = s.payload.values.default_version || 'auto'
    enableCache.value = s.payload.values.enable_cache === '1'
    const d = si.payload
    sysRows.value = [
      ['服务版本', d.version], ['识别引擎', d.engine],
      ['已就绪模型', (d.versions || []).map(v => `${v.version}${v.ready ? '' : '(未就绪)'}`).join('、') || '无（Mock降级）'],
      ['当前生效版本', d.resolved_version || '-'],
      ['每版本说明', (d.versions || []).map(v => `${v.version}: ${v.note}（字典${v.dict_size}字${v.cls_ready ? '，含方向分类' : ''}）`).join('；')],
      ['支持格式', (d.formats || []).join(' / ')],
      ['上传限制', `${d.max_file_mb}MB / 最大 ${Math.round(d.max_pixels / 10000) / 100}百万像素`],
      ['并发任务', d.max_concurrent], ['结果缓存', d.cache_enabled ? '启用' : '关闭'],
      ['推理线程', (s.payload.static || {}).num_threads], ['运行时', d.go + ' · ' + d.os],
      ['数据库大小', fmtSize(d.db_size || 0)],
    ]
    refreshEngine()
  } catch (e) {
    loadErr.value = describeErr(e)
    sysRows.value = []
  }
}

async function save() {
  await api('/v1/inksight/settings', {
    method: 'PUT', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ default_version: defaultVersion.value, enable_cache: enableCache.value ? '1' : '0' }),
  })
  app.defaultVersion = defaultVersion.value // 同步全局（识别页选择器即时跟随）
  toast('设置已保存')
  refreshEngine()
}

function saveApi() {
  setApiBase(apiBaseInput.value)
  toast('已保存后端地址')
  load()
}

onMounted(load)
</script>

<template>
  <div class="page settings-grid">
    <div class="settings-col">
      <div class="card fill-card">
        <div class="card-head">
          <div class="card-title">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 21v-6"/><path d="M4 9V3"/><path d="M12 21v-9"/><path d="M12 6V3"/><path d="M20 21v-4"/><path d="M20 11V3"/><path d="M2 15h4"/><path d="M10 6h4"/><path d="M18 17h4"/></svg>
            运行时设置
          </div>
          <span class="hint" style="margin-left:auto">保存后立即生效并持久化</span>
        </div>
        <div class="card-body">
          <div class="setting-row">
            <div><b>默认模型版本</b><div class="desc">auto 表示按 v6 &gt; v5 &gt; v4 优先级自动选择</div></div>
            <select v-model="defaultVersion">
              <option value="auto">auto</option>
              <option value="v6">v6</option>
              <option value="v5">v5</option>
              <option value="v4">v4</option>
            </select>
          </div>
          <div class="setting-row">
            <div><b>识别结果缓存</b><div class="desc">相同图片 + 版本 + 参数直接返回历史结果</div></div>
            <label class="switch"><input v-model="enableCache" type="checkbox"><span class="slider"></span></label>
          </div>
          <div style="margin-top:16px"><button class="btn" @click="save">保存设置</button></div>
        </div>
      </div>

      <div class="card fill-card">
        <div class="card-head">
          <div class="card-title">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="20" height="6" rx="2"/><rect x="2" y="13" width="20" height="6" rx="2"/><path d="M6 6h.01"/><path d="M6 16h.01"/></svg>
            后端连接
          </div>
        </div>
        <div class="card-body">
          <div class="field"><label>后端 API 地址</label><input v-model="apiBaseInput" type="text" placeholder="http://host:8006"></div>
          <div style="display:flex;align-items:center;gap:10px">
            <button class="btn" @click="saveApi">保存地址</button>
            <span class="hint">前端页面调用 OCR 后端的地址（默认取当前主机名 :8006）</span>
          </div>
        </div>
      </div>
    </div>

    <div class="card fill-card">
      <div class="card-head">
        <div class="card-title">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="5" width="14" height="14" rx="2"/><rect x="9" y="9" width="6" height="6"/><path d="M9 2v3"/><path d="M15 2v3"/><path d="M9 19v3"/><path d="M15 19v3"/><path d="M2 9h3"/><path d="M2 15h3"/><path d="M19 9h3"/><path d="M19 15h3"/></svg>
          系统信息
        </div>
      </div>
      <div class="card-body scroll-y">
        <div v-if="loadErr" class="kv">
          <div class="k">连接失败</div>
          <div class="v" style="color:var(--red)">{{ loadErr }}</div>
        </div>
        <div v-else class="kv">
          <template v-for="(row, i) in sysRows" :key="i">
            <div class="k">{{ row[0] }}</div>
            <div class="v">{{ row[1] ?? '-' }}</div>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>
