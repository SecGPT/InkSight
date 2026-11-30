package ocr

// idle.go — OCR 引擎空闲自动释放装饰器。
//
// 动机：PP-OCR 三代模型会话（v4/v5/v6 det/rec/cls，ONNX Runtime 原生侧）常驻是
// RSS 的大头（实机观测：满载态 RSS 显著高于释放态，模型侧占驻留主体），夜间/
// 零流量时段白占内存。空闲超时释放全部会话、下一个请求懒重建，重建对调用方透明
// （计入该请求耗时）。
//
// 形态：实现 domainocr.Engine 端口的装饰器（组合根包装注入，application 零改动），
// 内层 OnnxEngine/MockEngine 零改动——重建 = 全新实例（Close 旧实例 + 全新构造），
// CGO 指针全部换代，无残留状态；核心引擎的锁结构不被触碰。
//
// 释放门（三重，全部满足才释放——宁可晚放不早放，早放=CGO在飞崩溃）：
//   - lastUse 超过 ttl：识别入口打点（方法转发前）
//   - inFlight == 0：在飞识别计数（整图识别可达数秒~数十秒，lastUse 在入口打一次
//     会被长识别拖旧——计数器兜底长任务期间绝不释放；本项目 StreamRecognize 为
//     同步回调式、无独立会话对象，故无需额外的会话计数门）
//   - 已加载：eng == nil 时无事可做
//
// 元数据快照（health 只读语义：元数据轮询不得唤醒引擎）：Name/AvailableVersions/Resolve
// 在首次构建时快照，空闲释放后照常应答——看板/系统信息/设置页的元数据轮询不得
// 触发懒重建（否则 idle_ttl 永不生效）；同配置重建结果确定一致，快照等价可信。
//
// 巡检语义：time.AfterFunc 链周期巡检（间隔
// clamp(ttl/4, 500ms, 30s)）而非到点闹钟——释放落点 ∈ [ttl, ttl+巡检间隔]，
// 「晚放无害，早放才有害」；确有释放时 debug.FreeOSMemory() 立即归还 Go 堆页
// + mallopt.Trim() 收顶 native arena（空闲态毫秒级无感知）。

import (
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	domainocr "inksight/backend/internal/domain/ocr"
	"inksight/backend/pkg/mallopt"
)

// errEngineShutdown 引擎已随服务关闭（关闭后的请求不应到达此处——HTTP 已先行退出）
var errEngineShutdown = errors.New("OCR引擎已随服务关闭")

// metaSnapshot 元数据快照：首建/重建时采集，释放后供只读查询
type metaSnapshot struct {
	name        string
	versions    []domainocr.VersionInfo
	resolveOK   map[string]string // version → 解析结果
	resolveFail map[string]string // version → 错误文案
}

// idleEngine 空闲释放装饰器：实现 Engine 端口，内层实例按空闲策略换代
type idleEngine struct {
	build  func() (domainocr.Engine, error) // 重建闭包（组合根注入：newEngine 同款降级工厂）
	ttl    time.Duration                    // 空闲时限（>0；构造方保证）
	eng    domainocr.Engine                 // 当前内层实例（nil = 已空闲释放）
	closed bool

	mu       sync.Mutex // 保护 eng/换装与巡检释放（巡检持有 mu 期间完成 Close，秒级内不与请求竞争——空闲态无请求）
	lastUse  atomic.Int64
	inFlight atomic.Int64
	timer    *time.Timer

	meta metaSnapshot // 元数据快照（首建时采集；重建同配置结果一致，不刷新）
}

// WithIdleRelease 空闲释放包装：ttl<=0 返回原引擎（0=常驻不释放，零包装开销）。
// first 为组合根已构建的首个实例（启动即加载，与既有行为一致），rebuild 为
// 同配置工厂闭包（重建失败即请求失败并记日志，下个请求重试）。
func WithIdleRelease(first domainocr.Engine, rebuild func() (domainocr.Engine, error), ttl time.Duration) domainocr.Engine {
	if ttl <= 0 {
		return first
	}
	w := &idleEngine{build: rebuild, ttl: ttl, eng: first}
	w.snapshot(first)
	w.lastUse.Store(time.Now().UnixNano())
	w.schedule()
	logInfo("引擎空闲释放已启用",
		"ttl_sec", int(ttl.Seconds()),
		"sweep_interval", sweepInterval(ttl).String(),
		"hint", "0=常驻不释放（configs ocr.idle_ttl_sec）",
	)
	return w
}

// snapshot 采集内层引擎元数据（Name/版本就绪表/Resolve 结果表）
func (w *idleEngine) snapshot(e domainocr.Engine) {
	w.meta.name = e.Name()
	w.meta.versions = append([]domainocr.VersionInfo(nil), e.AvailableVersions()...)
	w.meta.resolveOK = map[string]string{}
	w.meta.resolveFail = map[string]string{}
	for _, v := range []string{"", "auto", "v4", "v5", "v6"} {
		if r, err := e.Resolve(v); err == nil {
			w.meta.resolveOK[v] = r
		} else {
			w.meta.resolveFail[v] = err.Error()
		}
	}
}

// sweepInterval 巡检间隔：clamp(ttl/4, 500ms, 30s)——ttl 调小回收跟着变快，
// 上限防高刷屏、下限保测试可快速回归
func sweepInterval(ttl time.Duration) time.Duration {
	d := ttl / 4
	if d < 500*time.Millisecond {
		d = 500 * time.Millisecond
	}
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d
}

// schedule 重排巡检（AfterFunc 链：触发前无 goroutine 存在，Stop 覆盖未触发的排定）。
// 持 mu：timer/closed 与 Close（锁内 Stop）互斥——无锁访问会被 -race 判定数据竞争
func (w *idleEngine) schedule() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.ttl <= 0 {
		return
	}
	w.timer = time.AfterFunc(sweepInterval(w.ttl), w.sweep)
}

// sweep 巡检一轮：满足释放门则换装释放（含 FreeOSMemory + Trim），随后锁外重排
func (w *idleEngine) sweep() {
	idle := time.Duration(time.Now().UnixNano() - w.lastUse.Load())
	func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.closed || w.ttl <= 0 {
			return
		}
		// 双重判定：原子计数在 mu 外读（快路径免锁）后，锁内复核（与请求路径互斥）
		if w.eng != nil && idle >= w.ttl && w.inFlight.Load() == 0 {
			e := w.eng
			w.eng = nil
			start := time.Now()
			e.Close()            // 释放落点 ∈ [ttl, ttl+巡检间隔]——晚放无害
			debug.FreeOSMemory() // Go 堆页立即归还
			mallopt.Trim()       // native 侧一次性收顶：ORT 线程 arena 碎片滞留兜底
			logInfo("引擎模型已释放（空闲超时）",
				"reason", "idle timeout",
				"idle_sec", idle.Seconds(),
				"ttl_sec", int(w.ttl.Seconds()),
				"release_cost_ms", time.Since(start).Milliseconds(),
			)
		}
	}()
	w.schedule() // 重排（自身持锁；closed/ttl 锁内复核，Close 后自动停摆）
}

// markUse 使用打点：识别入口转发前调用
func (w *idleEngine) markUse() { w.lastUse.Store(time.Now().UnixNano()) }

// withEngine 取内层实例（已释放则锁内懒重建；重建期间并发请求排队等同一把锁）
func (w *idleEngine) withEngine() (domainocr.Engine, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.eng != nil {
		return w.eng, nil
	}
	if w.closed {
		return nil, errEngineShutdown
	}
	start := time.Now()
	e, err := w.build()
	if err != nil {
		return nil, err
	}
	w.eng = e
	logInfo("引擎模型已重建（空闲唤醒）",
		"reason", "idle wake",
		"rebuild_cost_ms", time.Since(start).Milliseconds(),
	)
	return e, nil
}

// inFlightScope 在飞识别计数域：进入 +1、退出 -1（长识别期间禁止空闲释放）
func (w *idleEngine) inFlightScope() func() {
	w.inFlight.Add(1)
	return func() { w.inFlight.Add(-1) }
}

// ---- Engine 端口转发（用模型的方法：ensure + 打点 + 在飞计数）----

func (w *idleEngine) Recognize(img *domainocr.Image, version string, enableCls bool) (*domainocr.Result, error) {
	e, err := w.withEngine()
	if err != nil {
		return nil, err
	}
	w.markUse()
	defer w.inFlightScope()()
	defer w.markUse() // 识别结束重新打点：空闲时钟从完成时刻起算
	return e.Recognize(img, version, enableCls)
}

func (w *idleEngine) StreamRecognize(img *domainocr.Image, version string, enableCls bool,
	onLine func(index int, tb domainocr.TextBox)) (*domainocr.Result, error) {
	e, err := w.withEngine()
	if err != nil {
		return nil, err
	}
	w.markUse()
	defer w.inFlightScope()() // 同步回调式流式：整次调用即一个在飞域
	defer w.markUse()         // 识别结束重新打点：空闲时钟从完成时刻起算
	return e.StreamRecognize(img, version, enableCls, onLine)
}

// ---- 元数据只读端口（快照应答，绝不触发懒重建）----

func (w *idleEngine) Name() string { return w.meta.name }

func (w *idleEngine) AvailableVersions() []domainocr.VersionInfo {
	return append([]domainocr.VersionInfo(nil), w.meta.versions...)
}

// Resolve 按快照应答：命中结果表返回解析值、命中失败表返回同文案错误；
// 未记录的版本（快照时不存在）按就绪表生成与内层引擎同构的错误
func (w *idleEngine) Resolve(version string) (string, error) {
	if r, ok := w.meta.resolveOK[version]; ok {
		return r, nil
	}
	if msg, ok := w.meta.resolveFail[version]; ok {
		return "", errors.New(msg)
	}
	var ready []string
	for _, v := range w.meta.versions {
		if v.Ready {
			ready = append(ready, v.Version)
		}
	}
	return "", fmt.Errorf("模型版本 %s 不可用（已就绪: %v）", version, ready)
}

// Close 服务关闭入口（main 退出序列的 engine.Close 落点）：先停巡检再关内层。
// 幂等；释放日志 reason=shutdown 与空闲释放同构可检索。
func (w *idleEngine) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	if w.timer != nil {
		w.timer.Stop()
	}
	if w.eng != nil {
		e := w.eng
		w.eng = nil
		start := time.Now()
		e.Close()
		logInfo("引擎模型已释放（服务关闭）",
			"reason", "shutdown",
			"release_cost_ms", time.Since(start).Milliseconds(),
		)
	}
}
