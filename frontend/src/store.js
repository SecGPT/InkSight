import { reactive } from 'vue'
import { api } from './api'

// ---- 全局应用状态（引擎状态 / 默认模型版本 / 轻提示） ----
export const app = reactive({
  engineOk: null, // null=加载中 true/false
  engineText: '加载中…',
  defaultVersion: 'auto', // 服务端"默认模型版本"设置（识别页与设置页共享）
})

export async function refreshEngine() {
  try {
    const r = await api('/v1/inksight/system-info')
    const d = r.payload
    if (d.engine === 'onnxruntime') {
      app.engineOk = true
      app.engineText = '模型就绪 · ' + (d.resolved_version || '')
    } else {
      app.engineOk = false
      app.engineText = 'Mock 降级'
    }
  } catch (e) {
    app.engineOk = false
    app.engineText = '后端未连接'
  }
  // 默认版本随引擎状态一并刷新（识别页选择器初始化/设置页保存后共用）
  try {
    const r2 = await api('/v1/inksight/settings')
    app.defaultVersion = r2.payload.values.default_version || 'auto'
  } catch (e) { /* 保持现值 */ }
}

// ---- 轻提示（Toast） ----
export const toastState = reactive({ msg: '', show: false, err: false })
let toastTimer = null
export function toast(msg, err) {
  toastState.msg = msg
  toastState.err = !!err
  toastState.show = true
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (toastState.show = false), 2200)
}
