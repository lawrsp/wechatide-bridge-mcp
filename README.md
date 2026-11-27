# wechatide-bridge-mcp

在 Windows 上运行的小型 MCP 服务：通过微信开发者工具的 CLI（`cli.bat`）打开自动化端口，让运行在 WSL / Docker 里的 `miniprogram-automator` 可以连接；同时把 Windows 上的 `wechatide` CLI 代理成 MCP 工具，并把 `wechatide-skill` 技能组（根入口、9 个 scene、references 与 `tools.yaml`）内置为 MCP resources，供 agent 读取。

给 agent 用的操作说明见 [SKILL.md](SKILL.md)（可复制到 `.claude/skills/wechatide-automator/SKILL.md` 或 DSH 的 skills 目录）。内置的 `wechatide-skill` 组在仓库的 `skills/wechatide-skill/`，结构与被转发的上游技能组一一对应。

## 为什么需要它

微信开发者工具跑在 Windows 上，`cli.bat` 也只能在 Windows 上执行；而开发环境在 WSL 的 Docker 里，无法直接调用它。本程序运行在 **Windows 主机**上，对外提供 MCP（Streamable HTTP）服务：

```
WSL / Docker                                  Windows 主机
┌──────────────────────────┐          ┌──────────────────────────────────┐
│ MCP 客户端 / automator   │          │ wechatide-bridge-mcp             │
│                          │  HTTP    │   :8787  /mcp  /healthz          │
│  http://host.docker.     │ ───────► │        │                         │
│  internal:8787/mcp       │          │        │ cli.bat auto            │
│                          │          │        ▼                         │
│  ws://host.docker.       │ ◄─────── │  微信开发者工具 :9420            │
│  internal:9420           │   WS     │                                  │
└──────────────────────────┘          └──────────────────────────────────┘
```

## 前提

- Windows 上已安装并登录微信开发者工具（默认 CLI 路径
  `C:\Program Files (x86)\Tencent\微信web开发者工具\cli.bat`）。
- Windows 上已安装的开发者工具提供 `wechatide.cmd`（默认路径 `C:\Program Files (x86)\Tencent\微信web开发者工具\wechatide.cmd`，安装位置不同时用 `-wechatide` 覆盖）。bridge 用它转发开窗、登录、预览上传、编译、调试、云开发等操作。
- 开发者工具：**设置 → 安全设置**，打开「服务端口」以及 CLI / HTTP 调用。
- Windows 防火墙允许 Docker/WSL 访问 8787（MCP）和 9420（自动化端口）。
- `open_automation` 的 `project` 必须是 **Windows 能访问的路径**（如 `C:\work\miniprogram`）；`wechatide` 的 `--project` 同理。
- 本程序必须运行在 Windows 上，不能放在 Docker 里运行。

## 构建

Windows 上：

```powershell
go build -o wechatide-bridge-mcp.exe .
```

在 Linux / WSL 里交叉编译：

```bash
GOOS=windows GOARCH=amd64 go build -o wechatide-bridge-mcp.exe .
```

## 运行

```powershell
.\wechatide-bridge-mcp.exe
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-listen` | `0.0.0.0:8787` | 监听地址；用 `0.0.0.0` 才能被 Docker 访问 |
| `-wechat-cli` | 微信开发者工具默认 `cli.bat` 路径 | CLI 路径含空格/中文时用引号包住 |
| `-auto-port` | `9420` | 自动化端口 |
| `-advertise-host` | `host.docker.internal` | 返回给客户端的 `wsEndpoint` 主机名 |
| `-timeout` | `120s` | 等待自动化端口打开的最长时间 |
| `-wechatide` | `C:\Program Files (x86)\Tencent\微信web开发者工具\wechatide.cmd` | Windows 上 `wechatide` CLI 的路径；也可以只写命令名交给 PATH 解析 |
| `-wechatide-client` | `wechatide-bridge-mcp` | `wechatide -c` 的默认 client 名；单次调用可用 `client` 覆盖 |
| `-wechatide-timeout` | `120s` | 单次 `wechatide` 调用的默认超时 |

项目路径不通过启动参数配置，而是在每次调用 `open_automation` 时传入。

启动后可先验证连通性：

```bash
curl http://host.docker.internal:8787/healthz
# {"autoPort":9420,"automationOpen":false,"ok":true}
```

## 配置 MCP 客户端

MCP 端点为 `http://host.docker.internal:8787/mcp`（Streamable HTTP，协议版本 2025-06-18）。不同客户端的配置字段不同，典型形式：

```json
{
  "mcpServers": {
    "wechatide": {
      "type": "http",
      "url": "http://host.docker.internal:8787/mcp"
    }
  }
}
```

> 原生 Docker（非 Docker Desktop）默认没有 `host.docker.internal`，可用
> `--add-host=host.docker.internal:host-gateway`，或把地址换成 Windows 主机 IP。

## 工具

### `automation_status`

只检查端口，不启动任何进程。返回：

```json
{"open": true, "port": 9420, "wsEndpoint": "ws://host.docker.internal:9420", "project": "C:/work/miniprogram"}
```

`project` 只在 bridge 知道端口是它为哪个项目打开的时候出现（bridge 重启后不认识已经打开的端口，该字段为空）。

### `open_automation`

调用 `cli.bat auto --project <路径> --auto-port <端口>` 打开自动化端口。**幂等**：端口已经打开且属于同一个项目时直接返回，不会重复启动 CLI。

必填参数 `project`（Windows 路径）。返回：

```json
{
  "open": true,
  "port": 9420,
  "wsEndpoint": "ws://host.docker.internal:9420",
  "project": "C:/work/miniprogram",
  "alreadyOpen": false,
  "launched": true,
  "elapsedMs": 4200
}
```

CLI 非零退出或超时时，工具返回错误，并附带截断后的 CLI 输出。

### `wechatide`

把一次 `wechatide` 调用转发到 Windows 宿主，等价于：

```bash
wechatide -c <client> <tool> <args...> [--token=<token>]
```

```json
{
  "client": "Cursor",
  "tool": "open_project_window",
  "args": ["--project", "C:\\work\\miniprogram"],
  "timeoutSeconds": 120
}
```

- `client` 可省略，默认取 `-wechatide-client`；显式传入时须与开发者工具的授权弹窗一致，同一会话内不要变。
- `tool` 是注册表中的下划线工具名（见 `wechatide_skill` 里的 `references/tool-index.md`），不能以 `-` 开头。
- `args` 是工具名之后的参数数组；不要在 args 里传 `--token`，用 `token` 字段。
- 返回 `exitCode` / `stdout` / `stderr` / `durationMs`；非零退出仍保留完整输出，同时把这次调用标记为工具错误。
- 输出超过 64 KB 会截断（stdout/stderr 各自计算）并置 `truncated: true`。

### `wechatide_skill` 与 resources

- `wechatide_skill`：不传 `path` 时列出内置技能组全部 25 个文件；传相对路径读取内容，例如 `{"path":"skills/automator/SKILL.md"}`。
- 每个文件同时注册为 MCP resource：`wechatide://skill/<path>`，例如 `wechatide://skill/SKILL.md`。
- 技能组与上游 `wechatide-skill` 一一对应（根入口、9 个 scene、references、`wechatide-tools/references/tools.yaml`），只把调用方式改成 bridge 的 `wechatide` 工具；其中的路径参数仍必须是 Windows 路径。
- 内容来自仓库的 `skills/wechatide-skill/`，通过 `go:embed` 编进二进制；修改技能文本后需要重新构建。

## 多个项目

每次调用 `open_automation` 都要传 `project`，所以调用者可以按需切换项目。但同一个微信开发者工具实例同一时间只应自动化一个项目：端口已经为项目 A 打开时，再请求项目 B 会返回错误，而不是把 B 的测试连到 A 上。先关闭 A 的自动化（automator 的 `miniProgram.close()` 或关闭开发者工具窗口），再打开 B。

原生 CLI 并不保证同一实例并发驱动多个项目：`--auto-port` 是实例级的自动化端口，多个项目同时开启自动化会争抢 simulator / AppService，实测第二个项目容易出现 `simulator launch failed`，且只有前台项目能稳定响应。真正并行需要多个开发者工具实例（独立安装副本、独立 `--user-data-dir`、各自端口）。

## 典型工作流

1. 调用 `open_automation`，传入当前项目的 Windows 路径（或先 `automation_status`）。
2. 用返回的 `wsEndpoint` 连接 automator：

   ```js
   const automator = require('miniprogram-automator');
   const miniProgram = await automator.connect({
     wsEndpoint: 'ws://host.docker.internal:9420',
   });
   ```

3. 执行测试。
4. 如果自动化服务被关闭（`automation_status` 返回 `open: false`，或连接失败），再次调用 `open_automation` 即可。

### 非自动化操作

开窗、登录、预览上传、编译、调试、云开发等操作不在 bridge 的自动化工具里，用 `wechatide` 工具转发。先读技能组的根入口，再按 scene 选择工具。`wechatide_skill` 的 arguments：

```json
{"path": "SKILL.md"}
```

`wechatide` 的 arguments：
```json
{
  "client": "Cursor",
  "tool": "open_project_window",
  "args": ["--project", "C:\\work\\miniprogram"]
}
```

技能组里的 `references/tool-index.md` 和 `wechatide-tools/references/tools.yaml` 是工具名与参数的权威清单；scene 文档里的 `wechatide ...` 命令行只用于对照参数。

## 排障

- **超时 / 卡住**：开发者工具未登录、安全设置未开启 CLI/HTTP 调用、项目弹出了需要手动确认的对话框，或 `-wechat-cli` 路径不对。错误信息里会带 CLI 输出。
- **Docker 连不上 8787**：确认用 `-listen 0.0.0.0:8787` 启动、Windows 防火墙放行、容器内能解析 `host.docker.internal`。
- **automator 连不上 9420**：确认 `wsEndpoint` 的主机名是容器可达的地址（必要时改 `-advertise-host`），并放行 9420。
- **项目路径报错**：路径必须是 Windows 侧可见、开发者工具能打开的路径；Docker 内路径不可用。
- **端口被占用**：本工具以「端口已打开」为成功判据；若 9420 被别的进程占用，`automation_status` 也会报告 `open: true`，此时请换一个 `-auto-port`。
- **`wechatide` 找不到**：默认路径是 `C:\Program Files (x86)\Tencent\微信web开发者工具\wechatide.cmd`；如果开发者工具装在别处，用 `-wechatide` 指向实际的 `wechatide.cmd`。
- **`wechatide` 调用超时**：开发者工具弹出了授权/确认窗口，或操作本身较慢（上传、云函数部署）。到 Windows 上处理弹窗，或提高单次调用的 `timeoutSeconds`（上限 600）。
- **client 名不一致**：同一会话内固定用一个 `client`；改名会触发新的授权弹窗，表现为调用挂起直到超时。

## 安全说明

服务本身没有鉴权。它能：

- 以任意 `project` 参数在 Windows 上执行开发者工具 CLI（`cli.bat auto`）；
- 通过 `wechatide` 工具执行任意已注册命令，包括 `upload`、`auto_preview`、云数据库写入、`quit` 等有副作用的操作。

请只在可信的开发网络中使用，并避免把 8787 暴露到公网；不要把 MCP Token 或 CLI Token 写进仓库。
