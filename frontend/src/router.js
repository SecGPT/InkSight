import { createRouter, createWebHistory } from 'vue-router'
import Dashboard from './views/Dashboard.vue'
import Recognize from './views/Recognize.vue'
import History from './views/History.vue'
import Files from './views/Files.vue'
import Settings from './views/Settings.vue'

export default createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      component: Dashboard,
      meta: { title: '首页', desc: '识别量统计、引擎模型状态与最近记录' },
    },
    {
      path: '/recognize',
      component: Recognize,
      meta: { title: '文字识别', desc: '上传图片，自动定位并识别图中文字' },
    },
    {
      path: '/history',
      component: History,
      meta: { title: '识别历史', desc: '查看、修正与管理历史识别记录' },
    },
    {
      path: '/files',
      component: Files,
      meta: { title: '文件管理', desc: '已上传的图片文件、尺寸与备注' },
    },
    {
      path: '/settings',
      component: Settings,
      meta: { title: '系统设置', desc: '运行时偏好、后端连接与系统信息' },
    },
  ],
})
