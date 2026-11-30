package ocr

// idle_test.go 空闲释放装饰器生命周期测试（fake 引擎替身，不依赖真实模型/ORT）。
// 覆盖：释放→懒重建生命周期、TTL=0 直通、元数据快照不触发重建、在飞门阻止释放。

import (
	"sync/atomic"
	"testing"
	"time"

	domainocr "inksight/backend/internal/domain/ocr"
)

// fakeEngine 测试替身：记录 Close 次数；block 非 nil 时 Recognize 阻塞（在飞门测试用）
type fakeEngine struct {
	name   string
	closes atomic.Int64
	block  chan struct{}
}

func (f *fakeEngine) Name() string { return f.name }

func (f *fakeEngine) Recognize(_ *domainocr.Image, version string, _ bool) (*domainocr.Result, error) {
	if f.block != nil {
		<-f.block
	}
	return &domainocr.Result{Version: version}, nil
}

func (f *fakeEngine) StreamRecognize(_ *domainocr.Image, version string, _ bool,
	_ func(int, domainocr.TextBox)) (*domainocr.Result, error) {
	return &domainocr.Result{Version: version}, nil
}

func (f *fakeEngine) AvailableVersions() []domainocr.VersionInfo {
	return []domainocr.VersionInfo{{Version: "v6", Ready: true}, {Version: "v5", Ready: false}}
}

func (f *fakeEngine) Resolve(version string) (string, error) {
	if version == "" || version == "auto" || version == "v6" {
		return "v6", nil
	}
	return "", &versionError{version: version}
}

func (f *fakeEngine) Close() { f.closes.Add(1) }

// versionError Resolve 失败替身（错误文案经 snapshot 捕获为纯文本）
type versionError struct{ version string }

func (e *versionError) Error() string { return "模型版本 " + e.version + " 不可用" }

// TestIdleReleaseLifecycle 生命周期：加载 → 空闲释放 → 元数据只读不重建 → 请求懒重建
func TestIdleReleaseLifecycle(t *testing.T) {
	var builds atomic.Int64
	first := &fakeEngine{name: "fake"}
	var lastBuilt atomic.Pointer[fakeEngine]
	w := WithIdleRelease(first, func() (domainocr.Engine, error) {
		builds.Add(1)
		e := &fakeEngine{name: "fake"}
		lastBuilt.Store(e)
		return e, nil
	}, 300*time.Millisecond)
	defer w.Close()

	// 首次识别走首建实例
	if _, err := w.Recognize(&domainocr.Image{}, "v6", false); err != nil {
		t.Fatalf("首次识别失败: %v", err)
	}
	if builds.Load() != 0 {
		t.Fatalf("首次识别不应触发重建，builds=%d", builds.Load())
	}
	// 等待空闲释放（ttl=300ms + sweep 500ms，留裕量）
	time.Sleep(1100 * time.Millisecond)
	if first.closes.Load() != 1 {
		t.Fatalf("空闲释放未关闭内层实例，closes=%d", first.closes.Load())
	}
	// 元数据只读查询：不得触发懒重建（快照应答语义）
	if _, err := w.Resolve("v6"); err != nil {
		t.Fatalf("释放态 Resolve 应走快照: %v", err)
	}
	if _, err := w.Resolve("v7"); err == nil {
		t.Fatal("释放态 Resolve 未知版本应返回错误")
	}
	if len(w.AvailableVersions()) != 2 {
		t.Fatal("释放态 AvailableVersions 应走快照")
	}
	if builds.Load() != 0 {
		t.Fatalf("元数据查询触发了重建，builds=%d", builds.Load())
	}
	// 识别请求触发懒重建
	if _, err := w.Recognize(&domainocr.Image{}, "v6", false); err != nil {
		t.Fatalf("懒重建后识别失败: %v", err)
	}
	if builds.Load() != 1 {
		t.Fatalf("识别应触发一次重建，builds=%d", builds.Load())
	}
	if lastBuilt.Load().closes.Load() != 0 {
		t.Fatal("重建实例不应已被关闭")
	}
	// Close 关闭当前内层
	w.Close()
	if lastBuilt.Load().closes.Load() != 1 {
		t.Fatal("Close 未关闭重建实例")
	}
}

// TestIdleZeroPassthrough TTL=0 直通原引擎（常驻不释放，零包装开销）
func TestIdleZeroPassthrough(t *testing.T) {
	first := &fakeEngine{name: "fake"}
	w := WithIdleRelease(first, func() (domainocr.Engine, error) {
		t.Fatal("TTL=0 不应调用重建工厂")
		return nil, nil
	}, 0)
	if w != domainocr.Engine(first) {
		t.Fatal("TTL=0 应返回原引擎实例")
	}
	if _, err := w.Recognize(&domainocr.Image{}, "v6", false); err != nil {
		t.Fatalf("识别失败: %v", err)
	}
	w.Close()
	if first.closes.Load() != 1 {
		t.Fatalf("直通模式 Close 应到达内层，closes=%d", first.closes.Load())
	}
}

// TestInFlightGate 在飞识别期间禁止空闲释放（长识别保护）
func TestInFlightGate(t *testing.T) {
	block := make(chan struct{})
	first := &fakeEngine{name: "fake", block: block}
	var builds atomic.Int64
	w := WithIdleRelease(first, func() (domainocr.Engine, error) {
		builds.Add(1)
		return &fakeEngine{name: "fake"}, nil
	}, 200*time.Millisecond)
	defer w.Close()

	done := make(chan struct{})
	go func() {
		_, _ = w.Recognize(&domainocr.Image{}, "v6", false)
		close(done)
	}()
	// 等识别进入阻塞态，跨越一个巡检周期（500ms）——在飞门应阻止释放
	time.Sleep(800 * time.Millisecond)
	if first.closes.Load() != 0 {
		t.Fatal("在飞识别期间发生空闲释放")
	}
	close(block)
	<-done
	// 完成后（markUse 已刷新），等待下一巡检周期释放
	time.Sleep(800 * time.Millisecond)
	if first.closes.Load() != 1 {
		t.Fatalf("请求完成后未释放，closes=%d", first.closes.Load())
	}
}

// TestSweepInterval 巡检间隔夹取边界
func TestSweepInterval(t *testing.T) {
	cases := []struct {
		ttl, want time.Duration
	}{
		{time.Second, 500 * time.Millisecond}, // ttl/4 < 500ms → 下限
		{300 * time.Second, 30 * time.Second}, // ttl/4 > 30s → 上限
		{2 * time.Minute, 30 * time.Second},   // 边界值
		{40 * time.Second, 10 * time.Second},  // 中间值
	}
	for _, c := range cases {
		if got := sweepInterval(c.ttl); got != c.want {
			t.Errorf("sweepInterval(%v) = %v, want %v", c.ttl, got, c.want)
		}
	}
}

// 编译期确认 fakeEngine 实现 Engine 端口
var _ domainocr.Engine = (*fakeEngine)(nil)
