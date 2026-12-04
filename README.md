# webridge（wechatide-bridge）

跨主机调用微信开发者工具命令的 MCP 服务与命令行客户端。

`webridge` 运行在安装了微信开发者工具的宿主机上。客户端（Docker/WSL 容器、局域网另一台机器）用同一个二进制，把一次命令转发到宿主机执行。

客户端只面对**一套统一命令面**：会话、项目、编译、预览上传、自动化、调试、云开发都使用 `webridge <command>`，不需要区分底层是原生开发者工具 CLI 还是 wechatide CLI。

## 命名

- **webridge**：本项目，既是宿主机服务端（`webridge serve`），也是客户端（`webridge <command>`）。
- **wechatide**：微信开发者工具提供的另一个 CLI，是宿主机侧的转发目标之一，不是本项目。

## 架构

```text
Docker / WSL / 局域网机器
  │  webridge <command>  →  MCP: http://<bridge-host>:8787/mcp
  ▼
webridge serve（宿主机）
  ├─ 统一命令（会话、项目、编译、预览上传、自动化、调试、云开发）
  │    └─ 按能力转发给宿主机上的开发者工具
  └─ automator：打开 9420（或 --auto-port）并等待就绪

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
| `-cli-path` | Windows：`cli.bat`；其他系统：`cli` | 原生开发者工具 CLI 路径 |
| `-wechatide-path` | Windows：`wechatide.cmd`；其他系统：`wechatide` | wechatide CLI 路径 |
| `-wechatide-client` | `webridge` | wechatide 调用的默认 `client` |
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

命令按功能归集：

| 功能 | 命令 |
| --- | --- |
| 会话与窗口 | `check_wechatide_status`、`login`、`sync_login`、`auth`、`open_project_window`、`sync_open`、`close_project_window`、`sync_close`、`quit`、`sync_quit`、`get_user_appids`、`automation_runtime_info`、`polling_task_result` |
| 项目列表与代码片段 | `project_list`、`project_import`、`project_remove`、`share_minicode`、`import_minicode` |
| 预览与上传 | `auto_preview`、`sync_preview`、`create_preview_qrcode`、`upload`、`sync_upload` |
| 编译与刷新 | `simulator_open_page`、`simulator_refresh`、`compile_wxml`、`compile_wxss`、`build_npm` |
| 自动化 | `automator`、`automation_*` |
| 调试 | `get_simulator_console`、`get_simulator_network`、`simulator_screenshot`、`automation_wx_api`、`debug_clear_cache` |
| 云开发 | `cloud_*` |
| webridge 自身 | `serve`、`skill`、`health`、`version`、`help` |

连接地址：`--server`（放在命令前）或环境变量 `WEBRIDGE_SERVER`，默认 `http://127.0.0.1:8787/mcp`。

`webridge` 自己的选项（可放在命令后任意位置，`--` 之后全部透传）：

| 选项 | 说明 |
| --- | --- |
| `--client NAME` | 业务命令使用的 client 名；省略时用服务端配置 |
| `--token TOKEN` | 访问令牌；仅宿主机启用时使用 |
| `--timeout N` | 超时秒数，1–600，默认 300 |

输出默认 JSON。转发到宿主机的业务命令返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated` 等字段；非零 `exitCode` 时 `webridge` 也以同样退出码退出。`skill` / `health` / `version` / `help` / `serve` 是客户端自身命令，输出各自格式。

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

### 会话、项目与预览上传

```bash
# 状态与登录
webridge check_wechatide_status --skill-version 0.3.11 --client <clientName>
webridge login --type image --client <clientName>

# 项目窗口
webridge open_project_window --project "C:\work\app" --window-mode fullMode --client <clientName>
webridge close_project_window --project "C:\work\app" --client <clientName>

# 项目列表
webridge project_list --client <clientName>
webridge project_import --project "C:\work\app" --client <clientName>

# 预览与上传
webridge auto_preview --project "C:\work\app" --client <clientName>
webridge create_preview_qrcode --project "C:\work\app" --qr-format window --client <clientName>
webridge upload --project "C:\work\app" --upload-version 1.0.0 --desc "build 42" --client <clientName>
```

- 功能名和参数见 `webridge skill read references/command-index.md`。
- 返回 `pending + taskId` 时按异步任务规则处理：仅登录/客户端授权主动轮询，其他写操作提醒用户确认。
- `login` / `upload` / `quit` 等命令的具体参数以 `--help` 和技能包为准。

### 技能与探活

```bash
webridge skill list
webridge skill read references/command-index.md
webridge health
webridge version
```

`webridge skill` 读取当前客户端二进制内置的技能包，不需要 bridge 在线；`health` 和业务命令仍需要连接 bridge。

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

一个开发者工具实例同一时间只自动化一个项目。端口已为 A 打开时请求 B 会报错；先关闭 A、`miniProgram.close()` 或关闭窗口，再打开 B。需要真正并行时，使用多个开发者工具实例（独立安装副本、独立 user-data 目录、各自端口）和多个 bridge 实例。

## 技能包目录

仓库里的 `webridge-skill/` 是一个技能包：根 `SKILL.md` 是总览与路由，不写具体命令；每个功能目录下有自己的 `SKILL.md`；跨功能规则在 `references/`。它以本仓库 / 对应 bridge 发布包为准，不要把开发者工具安装目录里的旧技能整目录覆盖到它上面。

```text
webridge-skill/
├── SKILL.md                  # 总览、路由、共享约定（不含具体命令）
├── references/               # 命令索引、运行前检查、异步、安全、错误、注册表
├── initializer/              # 会话、登录、项目窗口、AppID、运行时
├── project-manager/          # 项目列表、代码片段、创建项目
├── project-config/           # project.config.json 本地配置
├── compiler/                 # 编译、刷新、构建 npm
├── previewer/                # 预览、二维码、上传
├── automator/                # 自动化端口与页面/画布自动化
├── debugger/                 # console/network/截图/缓存
└── cloudbase-operator/       # 云环境、云函数、云数据库、云存储、消息推送
```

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

MCP 工具：`cli`、`wechatide`、`webridge_skill`（列出/读取整份技能）；资源前缀 `webridge://skill/<path>`。共 19 个资源。`cli` / `wechatide` 是底层转发工具，客户端统一用 `webridge` 命令即可，不需要直接区分。

健康检查：

```bash
curl http://host.docker.internal:8787/healthz
# {"autoPort":9420,"automationOpen":false,"ok":true}
```

## 排障

| 现象 | 处理 |
| --- | --- |
| 客户端连不上 8787 | 服务是否监听 `0.0.0.0`；防火墙/安全组是否放行；`webridge --server ... health` |
| 命令报 CLI 不存在 | 用 `-cli-path` / `-wechatide-path` 指向实际入口；确认进程有权限执行 |
| `automator` 超时 | 宿主机开发者工具是否登录；安全设置是否开启 CLI/HTTP 调用；项目是否有阻塞弹窗；`-cli-timeout` 是否太短 |
| automator 连接被拒 | 端口没开或被关闭：再 `automator`；确认客户端能访问宿主机自动化端口；`wsEndpoint` 主机名是否可达 |
| 项目路径不可访问 | 传宿主机路径；Windows 用 `C:\...`，不要传容器挂载路径 |
| `already open for project` | 端口属于另一个项目：先关闭那个项目；或换开发者工具实例 |
| `simulator launch failed` | 同一实例多个项目争抢自动化资源：只保留一个项目，或改用多实例 |
| 技能改动没生效 | 技能是 `go:embed` 的，重新构建并重启服务 |

## 安全

服务没有鉴权。能访问 8787 的客户端可以：

- 执行上述统一命令（包括 `upload`、`quit`）；
- 执行项目删除、云函数部署、云数据库写入等有副作用的操作。

只在可信网络中使用，或在前置代理上加认证。不要把 8787 直接暴露到公网。
