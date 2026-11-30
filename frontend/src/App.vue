<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { app, refreshEngine, toastState } from './store'
import { apiState } from './api'

const route = useRoute()
const router = useRouter()

const meta = computed(() => route.meta || {})
const apiHost = computed(() => {
  try { return new URL(apiState.base).host } catch (e) { return apiState.base }
})

// ---- 分组菜单：文字识别（文字识别 / 识别历史）----
const isRecGroup = computed(() => route.path === '/recognize' || route.path === '/history')
const recGroupOpen = ref(isRecGroup.value) // 直达子路由时默认展开
watch(isRecGroup, v => { if (v) recGroupOpen.value = true }) // 导航进入子页时自动展开（离开不收起）

onMounted(() => {
  refreshEngine()
})
</script>

<template>
  <div class="app">
    <!-- ============ 侧边栏 ============ -->
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-logo">意</div>
        <div class="brand-name">会意 InkSight</div>
      </div>
      <div class="menu-label">功 能</div>
      <nav class="side-nav">
        <router-link to="/">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m3 10 9-7 9 7"/><path d="M5 9v11a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9"/><path d="M10 20v-6h4v6"/></svg>
          <span>首页</span>
        </router-link>
        <!-- 分组：文字识别（点击展开/收起子菜单） -->
        <div class="nav-group" :class="{ open: recGroupOpen }">
          <a class="nav-parent" :class="{ 'group-active': isRecGroup }" @click="recGroupOpen = !recGroupOpen">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 2 9 5-9 5-9-5 9-5Z"/><path d="m3 12 9 5 9-5"/><path d="m3 17 9 5 9-5"/></svg>
            <span>文字识别</span>
            <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 6 6 6-6 6"/></svg>
          </a>
          <div class="sub-nav">
            <router-link to="/recognize">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7V5a2 2 0 0 1 2-2h2"/><path d="M17 3h2a2 2 0 0 1 2 2v2"/><path d="M21 17v2a2 2 0 0 1-2 2h-2"/><path d="M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M7 8h8"/><path d="M7 12h11"/><path d="M7 16h6"/></svg>
              <span>文字识别</span>
            </router-link>
            <router-link to="/history">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
              <span>识别历史</span>
            </router-link>
          </div>
        </div>
        <router-link to="/files">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7a2 2 0 0 1 2-2h4l2 3h6a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2Z"/></svg>
          <span>文件管理</span>
        </router-link>
      </nav>
      <div class="menu-label">系 统</div>
      <nav class="side-nav">
        <router-link to="/settings">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 21v-6"/><path d="M4 9V3"/><path d="M12 21v-9"/><path d="M12 6V3"/><path d="M20 21v-4"/><path d="M20 11V3"/><path d="M2 15h4"/><path d="M10 6h4"/><path d="M18 17h4"/></svg>
          <span>系统设置</span>
        </router-link>
      </nav>
      <div class="side-foot">
        <div class="side-engine">
          <span class="dot" :style="{ background: app.engineOk === false ? (app.engineOk === null ? '#8f97a8' : '#dc2626') : undefined }"></span>
          <span>{{ app.engineText }}</span>
        </div>
        <div class="side-copy">Go · ONNX Runtime · SQLite</div>
      </div>
    </aside>

    <!-- ============ 主区域 ============ -->
    <div class="main">
      <header class="topbar">
        <div class="tb-title">
          <h1>{{ meta.title || '' }}</h1>
          <p>{{ meta.desc || '' }}</p>
        </div>
        <div class="tb-right">
          <span class="pill" title="点击配置后端地址" @click="router.push('/settings')">
            <span class="dot"></span><span>后端 {{ apiHost }}</span>
          </span>
        </div>
      </header>

      <main class="content">
        <router-view v-slot="{ Component }">
          <keep-alive><component :is="Component" /></keep-alive>
        </router-view>
      </main>
    </div>
  </div>

  <!-- ============ 全局轻提示 ============ -->
  <div class="toast" :class="{ show: toastState.show, err: toastState.err }">{{ toastState.msg }}</div>
</template>
