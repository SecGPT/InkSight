import { reactive } from 'vue'

// 后端 API 地址（可由设置页修改并持久化；默认取当前主机名 :8006）
// 2026-10 端口迁移（后端 8005→8006 / 前端 8006→8007）：旧 localStorage 值以 :8005 结尾时一次性迁移
const DEFAULT_BASE = `http://${location.hostname}:8006`
let apiBaseCache
const savedBase = localStorage.getItem('ocr_api_base')
if (savedBase && /:8005$/.test(savedBase.trim())) {
  const migrated = savedBase.trim().replace(/:8005$/, ':8006')
  localStorage.setItem('ocr_api_base', migrated)
  apiBaseCache = migrated
} else {
  apiBaseCache = savedBase
}
export const apiState = reactive({
  base: apiBaseCache || DEFAULT_BASE,
})

export function setApiBase(v) {
  apiState.base = String(v || '').trim().replace(/\/+$/, '') || DEFAULT_BASE
  localStorage.setItem('ocr_api_base', apiState.base)
}

// 统一请求封装：HTTP 非 2xx / 业务码非 0 抛异常。
// 异常携带业务信息：err.network=true（网络不通）、err.code（后端业务码，分段见 docs/03 错误码表）
export async function api(path, opts) {
  let res
  try {
    res = await fetch(apiState.base + path, opts)
  } catch (e) {
    const err = new Error('无法连接后端服务')
    err.network = true
    throw err
  }
  const json = await res.json().catch(() => ({}))
  if (!res.ok || (json.code !== undefined && json.code !== 0)) {
    const err = new Error(json.message || `HTTP ${res.status}`)
    err.code = json.code
    err.http = res.status
    throw err
  }
  return json
}

// 请求异常 → 用户可读文案（文案纪律与后端 docs/03 对齐）：
// 网络不通才提示检查启动；接口不存在优先怀疑前后端版本不一致（旧前端包请求已迁移路径的典型症状）
export function describeErr(e) {
  if (e && e.network) return `${e.message}（后端 ${apiState.base}，请确认已启动）`
  if (e && e.code === 10003) return '前后端版本不一致（接口不存在），请强刷页面（Ctrl+F5）或同步更新前后端'
  return (e && e.message) || '未知错误'
}

export async function sha256Hex(buf) {
  const d = await crypto.subtle.digest('SHA-256', buf)
  return [...new Uint8Array(d)].map(b => b.toString(16).padStart(2, '0')).join('')
}
