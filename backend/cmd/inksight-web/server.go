// inksight-web 独立前端静态服务（读取 config.json 的 frontend 配置，默认 :8007）
// 托管 frontend/（Vue 3 + Vite 工程）的构建产物 build/web/；开发模式请用 `make web-dev`。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type frontendConfig struct {
	Frontend struct {
		Dir  string `json:"dir"`
		Port int    `json:"port"`
	} `json:"frontend"`
}

func main() {
	configPath := flag.String("config", "./configs/config.json", "配置文件路径")
	flag.Parse()

	raw, err := os.ReadFile(*configPath)
	if err != nil {
		log.Fatalf("读取配置失败: %v", err)
	}
	cfg := frontendConfig{}
	cfg.Frontend.Dir = "./build/web"
	cfg.Frontend.Port = 8007
	if err := json.Unmarshal(raw, &cfg); err != nil {
		log.Fatalf("解析配置失败: %v", err)
	}

	dir, _ := filepath.Abs(cfg.Frontend.Dir)
	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil {
		log.Printf("警告: %s 不存在，页面将显示构建提示", index)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(index); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			fmt.Fprintf(w, `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="UTF-8"><title>会意 InkSight - 前端未构建</title></head>
<body style="font-family:sans-serif;background:#f2f4f8;color:#101828;display:flex;align-items:center;justify-content:center;height:100vh;margin:0">
<div style="background:#fff;border:1px solid #e6eaf2;border-radius:12px;padding:32px 40px;max-width:560px">
<h2 style="margin:0 0 12px">前端页面尚未构建</h2>
<p style="color:#586074;line-height:1.8;margin:0 0 8px">本服务托管 <code>build/web</code> 构建产物，当前目录为空。任选其一：</p>
<p style="color:#586074;line-height:1.8;margin:0 0 4px">· 开发模式（热更新）：<code>make web-dev</code></p>
<p style="color:#586074;line-height:1.8;margin:0 0 4px">· 生产构建：<code>make web</code> 后重启本服务</p>
<p style="color:#98a2b3;line-height:1.6;margin:0">— 会意 InkSight</p>
</div></body></html>`)
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		full := filepath.Join(dir, filepath.Clean("/"+p))
		fallback := false
		if st, err := os.Stat(full); err != nil || st.IsDir() {
			full = index // SPA history 路由回退
			fallback = true
		}
		// 缓存策略：HTML（含 SPA 回退）一律 no-cache，保证发版后浏览器立即取到新页面与新的资源引用；
		// 带内容哈希的 assets 产物长缓存（内容变化即文件名变化，immutable 免去再验证请求）
		switch {
		case fallback, strings.HasSuffix(full, "index.html"):
			w.Header().Set("Cache-Control", "no-cache")
		case strings.Contains(filepath.ToSlash(full), "/assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, full)
	})

	addr := fmt.Sprintf("0.0.0.0:%d", cfg.Frontend.Port)
	log.Printf("前端服务: http://localhost:%d (dir=%s)", cfg.Frontend.Port, dir)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("启动失败: %v", err)
	}
}
