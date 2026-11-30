#!/usr/bin/env bash
# 会意 InkSight 停止（部署包内运行；PID 优先，孤儿进程按可执行文件真实路径精确匹配）
cd "$(dirname "$0")/../.."
ROOT="$(pwd -P)"
hit=0

# 1) PID 文件：先校验进程存在，再发送停止信号
for f in .cache/server.pid .cache/web.pid; do
  if [ -f "$f" ]; then
    pid="$(cat "$f" 2>/dev/null)"
    if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null && echo ">> 已发送停止信号: PID $pid"
      hit=1
    fi
    rm -f "$f"
  fi
done

# 2) 孤儿兜底：仅停止可执行文件位于当前部署包 bin/ 下的进程，禁止按进程名全量清理
pids=""
for pid in $(pgrep -f 'inksight-(server|web)-' 2>/dev/null); do
  [ "$pid" = "$$" ] && continue
  exe="$(readlink -f /proc/$pid/exe 2>/dev/null)" || continue
  case "$exe" in
    "$ROOT/bin/inksight-server-"*|"$ROOT/bin/inksight-web-"*)
      pids="$pids $pid"
      ;;
  esac
done
if [ -n "$pids" ]; then
  echo ">> 孤儿兜底停止:$pids"
  kill $pids 2>/dev/null || true
  hit=1
fi

[ "$hit" -eq 1 ] && sleep 1

# 3) 未退出的本项目进程强制结束
if [ -n "$pids" ]; then
  for pid in $pids; do
    kill -0 "$pid" 2>/dev/null || continue
    kill -9 "$pid" 2>/dev/null && echo ">> 强制结束: PID $pid"
  done
fi
[ "$hit" -eq 1 ] || echo ">> 前后端服务未在运行"
echo ">> stop 完成"
