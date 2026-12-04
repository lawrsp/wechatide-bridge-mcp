# webridge（wechatide-bridge）

跨主机调用微信开发者工具命令的 MCP 服务与命令行客户端。

`webridge` 运行在安装了微信开发者工具 CLI 的宿主机上。客户端（Docker/WSL 容器、局域网另一台机器）用同一个二进制，把一次命令转发到宿主机执行：

| 命令 | 用途 |
| --- | --- |
| `webridge automator` / `sync_*` | 自动化端口、开窗、登录、预览、上传、退出 |
| `webridge <tool>` | 项目窗口、编译、预览上传、调试、云开发、`automation_*` 等业务功能 |

每个命令都是“一次调用 → 宿主机执行一次命令 → 返回退出码和输出”。`automator` 是唯一带就绪等待的命令：打开自动化端口，等端口可连接后返回 `wsEndpoint`，供 `miniprogram-automator` 连接。

本项目不是 Windows 专属：默认路径按运行平台选择，也可以在启动时用 `-cli-path` / `-wechatide-path` 指向任意安装位置。Docker、WSL、局域网都只是“客户端到宿主机”的网络关系。

## 命名

- **webridge**：本项目，既是宿主机服务端（`webridge serve`），也是客户端（`webridge <command>`）。
- **wechatide**：微信开发者工具提供的另一个 CLI，是转发目标之一，不是本项目。

## 架构

```text
Docker / WSL / 局域网机器
  │  webridge <command>  →  MCP: http://<bridge-host>:8787/mcp
  ▼
webridge serve（宿主机）
  ├─ sync_*        → cli.bat / cli
  │                  └─ automator: 打开 9420（或 --auto-port）并等待就绪
  └─ <wechatide tool> → wechatide CLI

automator 从客户端连接：
  ws://<bridge-host>:9420
```

MCP 端口（8787）和自动化端口（9420）是两个端口：前者走命令转发，后者走 automator 的 WebSocket。

## 前提

- 宿主机已安装微信开发者工具并登录；在「设置 → 安全设置」中开启服务端口与 CLI/HTTP 调用。
- 客户端能访问宿主机 8787 和自动化端口。
- 项目路径必须是 **宿主机可见的绝对路径**：Windows 如 `C:\work\app`，Linux/macOS 如 `/work/app`。客户端容器内的路径不可用。

## 构建

```bash
go build -o webridge .
# Windows
GOOS=windows GOARCH=amd64 go build -trimpath -o webridge.exe .
```

技能文本通过 `go:embed` 编进二进制；修改 `webridge-skill/` 下的文件后要重新构建。

## 启动服务（宿主机）

```bash
webridge serve -listen 0.0.0.0:8787
```

显式指定 CLI 路径（非默认安装、Linux/macOS、或使用 wrapper 时）：

```bash
webridge serve -listen 0.0.0.0:8787 \
  -cli-path "C:\Program Files (x86)\Tencent\微信web开发者工具\cli.bat" \
  -wechatide-path "C:\Program Files (x86)\Tencent\微信web开发者工具\wechatide.cmd"
```

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `-listen` | `0.0.0.0:8787` | 监听地址；客户端需要能访问 |
| `-cli-path` | Windows：`cli.bat`；其他系统：`cli` | 原生 CLI 路径 |
| `-wechatide-path` | Windows：`wechatide.cmd`；其他系统：`wechatide` | wechatide CLI 路径 |
| `-wechatide-client` | `webridge` | wechatide 命令的默认 `client` |
| `-auto-port` | `9420` | `automator` 的默认自动化端口 |
| `-advertise-host` | 空 | `wsEndpoint` 使用的主机名；空则取请求的 Host |
| `-cli-timeout` | `120s` | 单次 `cli` 命令超时，也是 `automator` 等待端口的上限 |
| `-wechatide-timeout` | `120s` | 单次 wechatide 命令超时 |

### 关于 `-advertise-host`

`automator` 返回的 `wsEndpoint` 必须是 **客户端可达的地址**：

- 客户端在 Docker 里，通常用 `host.docker.internal` 访问宿主机；默认从 MCP 请求的 Host 推导。
- 客户端在局域网另一台机器，用宿主机局域网 IP 访问；同样从请求 Host 推导。
- 如果客户端访问 bridge 的地址和连接自动化端口的地址不同，显式设置 `-advertise-host`。

不要把它设成 `127.0.0.1`：在容器里那只指向容器自己。

## 客户端命令

命令只有一个字段，后面全是参数：

```text
webridge <command> [args...] [--client NAME] [--token TOKEN] [--timeout N]
```

- 同步命令：`automator`（自动化端口）、`sync_open`、`sync_close`、`sync_login`、`sync_preview`、`sync_upload`、`sync_quit`。
- 其余命令名即功能名，例如 `check_wechatide_status`、`open_project_window`、`login`、`upload`、`automation_navigate`。
- `serve`、`skill`、`health`、`version`、`help` 是 `webridge` 自身的命令。

连接地址：`--server`（放在命令前）或环境变量 `WEBRIDGE_SERVER`，默认 `http://127.0.0.1:8787/mcp`。

```bash
webridge --server http://192.168.1.10:8787/mcp automator --project "C:\work\app"
```

`webridge` 自己的选项（可放在命令后任意位置，`--` 之后全部透传）：

| 选项 | 说明 |
| --- | --- |
| `--client NAME` | 业务功能使用的 client 名；省略时用服务端配置 |
| `--token TOKEN` | 访问令牌；仅宿主机启用时使用 |
| `--timeout N` | 超时秒数，1–600，默认 300 |

输出默认 JSON。所有命令返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated` 等字段；非零 `exitCode` 时 `webridge` 以同样退出码退出。

### `automator`：打开/复用自动化端口

```bash
webridge automator --project "C:\work\app"
```

- `--project` 必填；`--auto-port` 可省略，省略时用默认端口。
- 其他参数（如 `--auto-account`）透传；`--trust-project` 会被拒绝。
- 幂等：同一项目、同一端口已打开时返回 `alreadyOpen: true`，不重复打开。
- 返回 `open`、`port`、`project`、`wsEndpoint`、`alreadyOpen`、`launched`、`elapsedMs`。

```json
{
  "open": true,
  "port": 9420,
  "project": "C:\\work\\app",
  "wsEndpoint": "ws://host.docker.internal:9420",
  "alreadyOpen": false,
  "launched": true,
  "elapsedMs": 4200
}
```

### 其他 `sync_*` 命令

```bash
webridge sync_open    --project "C:\work\app"
webridge sync_close   --project "C:\work\app"
webridge sync_login
webridge sync_preview --project "C:\work\app"
webridge sync_upload  --project "C:\work\app" --version 1.0.0 --desc "test build"
webridge sync_quit
```

参数原样传给该操作；不确定时加 `--help`：`webridge sync_preview --help`。

### 业务功能

```bash
webridge check_wechatide_status --skill-version 0.3.11
webridge open_project_window --project "C:\work\app"
webridge login --type image
webridge upload --project "C:\work\app" --upload-version 1.0.0 --desc "build 42"
```

- 功能名和参数见 `webridge skill read wechatide/references/tool-index.md`。
- `login` / `upload` / `quit` 支持 `taskId`、`--upload-version`；同步版本是 `sync_login` / `sync_upload` / `sync_quit`。
- 返回 `pending + taskId` 时按异步任务轮询 `polling_task_result`。

### 技能与探活

```bash
webridge skill list
webridge skill read wechatide/references/tool-index.md
webridge health
webridge version
```

## 工作流：跑 automator

1. 拿 `wsEndpoint`：

   ```bash
   webridge automator --project "C:\work\app"
   ```

2. 在客户端连接：

   ```js
   const automator = require('miniprogram-automator')
   const miniProgram = await automator.connect({ wsEndpoint })
   ```

3. 执行测试。automator 关闭了自动化服务（连接断开、`webridge health` 的 `automationOpen` 为 `false`）时，重复第 1 步再 `connect`。

一个开发者工具实例同一时间只自动化一个项目。端口已为 A 打开时请求 B 会报错；先 `sync_close` A、`miniProgram.close()` 或关闭窗口，再打开 B。需要真正并行时，使用多个开发者工具实例（独立安装副本、独立 user-data 目录、各自端口）和多个 bridge 实例。

## 技能安装

仓库里的 `webridge-skill/` 是一个技能包，唯一的 `SKILL.md` 是主入口，命令说明和 wechatide 规则都在里面；`wechatide/` 下是 24 个详细参考文件。

```bash
mkdir -p ~/.dsh/skills
cp -r webridge-skill ~/.dsh/skills/webridge
```

只有主 `SKILL.md` 设置了 `disable-model-invocation: true`，需要手动用 `/webridge` 调用。

## 直接使用 MCP

`webridge serve` 仍然暴露标准 MCP Streamable HTTP 接口，其他 MCP 客户端可以直接连接：

```json
{
  "mcpServers": {
    "wechatide-bridge": {
      "type": "streamable-http",
      "url": "http://host.docker.internal:8787/mcp"
    }
  }
}
```

MCP 工具：`cli`、`wechatide`、`webridge_skill`（列出/读取整份技能）；资源前缀 `webridge://skill/<path>`。共 25 个资源。

健康检查：

```bash
curl http://host.docker.internal:8787/healthz
# {"autoPort":9420,"automationOpen":false,"ok":true}
```

## 排障

| 现象 | 处理 |
| --- | --- |
| 客户端连不上 8787 | 服务是否监听 `0.0.0.0`；防火墙/安全组是否放行；`webridge --server ... health` |
| `sync_*` 报 CLI 不存在 | 用 `-cli-path` 指向实际 `cli.bat` / `cli`；确认进程有权限执行 |
| wechatide 命令报 CLI 不存在 | 用 `-wechatide-path` 指向实际 `wechatide.cmd` / `wechatide` |
| `automator` 超时 | 宿主机开发者工具是否登录；安全设置是否开启 CLI/HTTP 调用；项目是否有阻塞弹窗；`-cli-timeout` 是否太短 |
| automator 连接被拒 | 端口没开或被关闭：再 `automator`；确认客户端能访问宿主机自动化端口；`wsEndpoint` 主机名是否可达 |
| 项目路径不可访问 | 传宿主机路径；Windows 用 `C:\...`，不要传容器挂载路径 |
| `already open for project` | 端口属于另一个项目：先 `sync_close` 或关闭那个项目；或换 IDE 实例 |
| `simulator launch failed` | 同一 IDE 实例多个项目争抢自动化资源：只保留一个项目，或改用多实例 |
| 技能改动没生效 | 技能是 `go:embed` 的，重新构建并重启服务 |

## 安全

服务没有鉴权。能访问 8787 的客户端可以：

- 执行上述 `sync_*` 命令（包括 `sync_upload`、`sync_quit`）；
- 执行 wechatide 的任意工具（包括项目删除、云函数部署、云数据库写入等）。

只在可信网络中使用，或在前置代理上加认证。不要把 8787 直接暴露到公网。
