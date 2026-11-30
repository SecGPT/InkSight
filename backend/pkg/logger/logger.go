// Package logger 基于标准库 slog 的结构化日志（控制台 + 文件双输出，零外部依赖）。
//
// 双通道输出：
//   - 控制台：人读格式「时间 等级 [模块] 消息 key=value」，等级彩色标签，终端检测自动开关颜色
//   - 文件  ：slog 标准文本格式（含完整日期），供 grep / 采集工具定位排查
//
// 等级约定：
//   - debug：调试细节（单条请求的中间过程、探活等高频事件），默认不落盘不显示
//   - info ：关键流程节点（启动/就绪/请求完成/设置变更），生产默认级
//   - warn ：可恢复异常或需关注的事件（解析失败、慢请求、降级），不中断服务
//   - error：操作失败且影响结果（识别失败、落库失败、监听失败），必须处理
//
// 使用约定：
//   - 模块日志器：log := logger.New("api")，输出自动带 [api]，便于按模块过滤
//   - 请求排查：始终携带 request_id（与响应头 X-Request-ID 一致），可串联整条链路
//   - 数值耗时统一用 cost_ms（毫秒整数），版本/页数/行数等计数直接给数值便于聚合
package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
)

var (
	// Logger 全局日志器；InitLogger 之前为 nil，此时兜底输出到控制台
	Logger *slog.Logger

	file *os.File // 日志文件句柄（未启用文件输出时为 nil）
	mu   sync.Mutex
)

// InitLogger 初始化全局日志器。
// path 为空时仅输出控制台；level 取 debug/info/warn/error（大小写不敏感，未知值回退 info）。
func InitLogger(path, level string) error {
	mu.Lock()
	defer mu.Unlock()

	lvl := parseLevel(level)

	// 控制台通道：人读格式（重定向到管道/文件时自动关闭颜色）
	console := &consoleHandler{
		lvl:   lvl,
		w:     os.Stdout,
		color: isTerminal(os.Stdout),
	}

	writers := []slog.Handler{console}
	if path != "" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return fmt.Errorf("打开日志文件失败: %w", err)
		}
		file = f
		// 文件通道：slog 标准文本格式，含完整时间戳，可被日志系统直接解析
		writers = append(writers, slog.NewTextHandler(f, &slog.HandlerOptions{Level: lvl}))
	}

	Logger = slog.New(&multiHandler{hs: writers})
	slog.SetDefault(Logger)
	return nil
}

// New 返回带模块标签的子日志器，输出形如「14:03:21.108 INF [api] 消息 …」。
// 模块名建议取包级职责：main / http / api / engine / db。
// 内部为动态委托：包级 var 初始化可能早于 InitLogger，因此每次打日志时才解析
// 全局日志器，保证初始化前后取到的模块日志器行为一致（文件/等级配置生效）。
func New(module string) *slog.Logger {
	return slog.New(&moduleHandler{mod: module})
}

// ---- 模块 Handler：注入 mod 属性后委托给当前全局日志器 ----

type moduleHandler struct {
	mod   string
	extra []slog.Attr // WithAttrs 追加的固定属性（随每条记录输出）
}

func (h *moduleHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return getLogger().Enabled(ctx, l)
}

func (h *moduleHandler) Handle(ctx context.Context, r slog.Record) error {
	nr := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	nr.AddAttrs(slog.String("mod", h.mod))
	nr.AddAttrs(h.extra...)
	r.Attrs(func(a slog.Attr) bool { nr.AddAttrs(a); return true })
	return getLogger().Handler().Handle(ctx, nr)
}

func (h *moduleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.extra = append(append([]slog.Attr{}, h.extra...), attrs...)
	return &c
}

func (h *moduleHandler) WithGroup(string) slog.Handler { return h } // 本项目未使用分组

// ---- 包级便捷方法（无模块标签，供零散调用；业务代码建议用 New 取模块日志器）----

func Debug(msg string, args ...any) { getLogger().Debug(msg, args...) }
func Info(msg string, args ...any)  { getLogger().Info(msg, args...) }
func Warn(msg string, args ...any)  { getLogger().Warn(msg, args...) }
func Error(msg string, args ...any) { getLogger().Error(msg, args...) }

// Fatal 打印 error 日志后立即退出进程（用于启动阶段不可恢复的错误）
func Fatal(msg string, args ...any) {
	l := getLogger()
	l.Error(msg, args...)
	os.Exit(1)
}

// Sync 将文件日志刷盘（main 退出前 defer 调用）
func Sync() {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = file.Sync()
	}
}

// getLogger 取全局日志器；InitLogger 未调用时兜底为控制台 info 级（如单元测试）
func getLogger() *slog.Logger {
	mu.Lock()
	defer mu.Unlock()
	if Logger == nil {
		Logger = slog.New(&consoleHandler{w: os.Stdout, lvl: slog.LevelInfo})
	}
	return Logger
}

// parseLevel 解析等级文本；空串/未知值回退 info（slog 原生支持 DEBUG+2 形式的微调）
func parseLevel(s string) slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(strings.TrimSpace(s))); err != nil {
		return slog.LevelInfo
	}
	return l
}

// isTerminal 判断文件是否为终端（重定向到管道/文件时不输出颜色转义）
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// ---- 多通道 Handler：一条日志同时分发到控制台与文件 ----

type multiHandler struct{ hs []slog.Handler }

func (m *multiHandler) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range m.hs {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, r slog.Record) error {
	for _, h := range m.hs {
		if h.Enabled(ctx, r.Level) {
			if err := h.Handle(ctx, r); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	hs := make([]slog.Handler, len(m.hs))
	for i, h := range m.hs {
		hs[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{hs: hs}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	hs := make([]slog.Handler, len(m.hs))
	for i, h := range m.hs {
		hs[i] = h.WithGroup(name)
	}
	return &multiHandler{hs: hs}
}

// ---- 控制台 Handler：人读格式 ----
//
// 输出示例：
//   14:03:21.108 INF [api] 识别完成 request_id=a1b2 version=v6 pages=1 lines=12 cost_ms=612 record_id=18
//   14:03:25.331 ERR [engine] 识别失败 request_id=c3d4 error="模型文件缺失"

type consoleHandler struct {
	lvl   slog.Level
	w     io.Writer
	color bool
	attrs []slog.Attr // WithAttrs 累积的固定属性（含 New() 注入的 mod）
}

func (h *consoleHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.lvl }

func (h *consoleHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder

	// 时间（日内精度足够，日期看文件通道或启动行）
	b.WriteString(r.Time.Format("15:04:05.000"))
	b.WriteByte(' ')

	// 等级标签（彩色三字码）
	b.WriteString(levelTag(r.Level, h.color))

	// 模块标签 [mod]：优先取固定属性（WithAttrs 链），其次取本次记录属性（New 注入）
	mod := attrValue(h.attrs, "mod")
	if mod == "" {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "mod" && mod == "" {
				mod = a.Value.String()
			}
			return mod == ""
		})
	}
	if mod != "" {
		if h.color {
			b.WriteString(" \x1b[90m[\x1b[0m" + mod + "\x1b[90m]\x1b[0m")
		} else {
			b.WriteString(" [" + mod + "]")
		}
	}

	// 消息体
	b.WriteByte(' ')
	b.WriteString(r.Message)

	// 固定属性 + 本次记录属性，统一 key=value 追加（mod 已展示，跳过）
	for _, a := range h.attrs {
		if a.Key != "mod" {
			appendAttr(&b, a, h.color)
		}
	}
	r.Attrs(func(a slog.Attr) bool {
		if a.Key != "mod" {
			appendAttr(&b, a, h.color)
		}
		return true
	})

	b.WriteByte('\n')
	_, err := io.WriteString(h.w, b.String())
	return err
}

func (h *consoleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	return &c
}

func (h *consoleHandler) WithGroup(string) slog.Handler { return h } // 本项目未使用分组

// appendAttr 追加「 key=value」；key 着灰色，含空白/引号的值加引号
func appendAttr(b *strings.Builder, a slog.Attr, color bool) {
	if a.Equal(slog.Attr{}) {
		return
	}
	b.WriteByte(' ')
	if color {
		b.WriteString("\x1b[90m" + a.Key + "\x1b[0m=")
	} else {
		b.WriteString(a.Key + "=")
	}
	b.WriteString(fmtValue(a.Value))
}

// fmtValue 属性值格式化：空串或含空白/引号时加引号，其余原样（保持紧凑）
func fmtValue(v slog.Value) string {
	s := v.String()
	if s == "" || strings.ContainsAny(s, " \t\"") {
		return strconv.Quote(s)
	}
	return s
}

// attrValue 取固定属性中指定 key 的值
func attrValue(attrs []slog.Attr, key string) string {
	for _, a := range attrs {
		if a.Key == key {
			return a.Value.String()
		}
	}
	return ""
}

// levelTag 三字码等级标签：DBG灰 / INF青 / WRN黄 / ERR红
func levelTag(l slog.Level, color bool) string {
	var tag, c string
	switch {
	case l >= slog.LevelError:
		tag, c = "ERR", "\x1b[31m"
	case l >= slog.LevelWarn:
		tag, c = "WRN", "\x1b[33m"
	case l >= slog.LevelInfo:
		tag, c = "INF", "\x1b[36m"
	default:
		tag, c = "DBG", "\x1b[90m"
	}
	if !color {
		return tag
	}
	return c + tag + "\x1b[0m"
}

// 确保实现了 slog.Handler 接口（编译期检查）
var _ slog.Handler = (*consoleHandler)(nil)
var _ slog.Handler = (*multiHandler)(nil)
