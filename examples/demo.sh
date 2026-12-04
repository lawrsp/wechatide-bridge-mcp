#!/usr/bin/env bash
# 在 Docker/WSL 容器或局域网另一台机器上调用 webridge。
# 用法：
#   BRIDGE=http://host.docker.internal:8787/mcp PROJECT='C:\work\app' ./examples/demo.sh
set -euo pipefail

BRIDGE="${BRIDGE:-http://host.docker.internal:8787/mcp}"
PROJECT="${PROJECT:-C:\\work\\app}"

# 1. 探活
webridge --server "$BRIDGE" health

# 2. 打开自动化端口，拿到 wsEndpoint
webridge --server "$BRIDGE" automator --project "$PROJECT"

# 3. 读技能参考文档
webridge --server "$BRIDGE" skill read wechatide/references/tool-index.md | head -n 20

# 4. 调一个 wechatide 工具
webridge --server "$BRIDGE" check_wechatide_status --skill-version 0.3.11 --client demo

# 5. 关闭项目窗口
webridge --server "$BRIDGE" sync_close --project "$PROJECT"
