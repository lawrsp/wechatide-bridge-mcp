# wechatide-bridge-mcp

跨主机调用微信开发者工具命令的 MCP 转发服务。

`wechatide-bridge` 运行在安装了微信开发者工具 CLI 的主机上，把来自 Docker/WSL 容器或局域网另一台机器的调用，转发到宿主机上的两个命令行工具：

| MCP 工具 | 宿主机命令 | 用途 |
| --- | --- | --- |
| `cli` | `cli` / `cli.bat` | 原生开发者工具 CLI：`auto` 打开自动化端口，以及 `open`、`close`、`login`、`preview`、`upload`、`quit` |
| `wechatide` | `wechatide` | wechatide CLI：项目窗口、编译、预览上传、调试、云开发等 |

两个工具都是“一次调用 → 在宿主机执行一次命令 → 返回退出码和输出”。`cli` 的 `auto` 是唯一带就绪等待的命令：它会打开自动化端口，等端口可连接后返回 `wsEndpoint`，供 `miniprogram-automator` 连接。

本项目不是 Windows 专属：默认路径按运行平台选择，也可以在启动时用 `-cli-path` / `-wechatide-path` 指向任意安装位置。Docker、WSL、局域网都只是“客户端到 bridge 主机”的网络关系。

## 命名

- **wechatide-bridge**：本项目，MCP 转发服务。
- **wechatide**：微信开发者工具提供的另一个 CLI，是本项目转发的目标之一，不是本项目。

## 架构

```text
Docker / WSL / 局域网机器
  │  MCP: http://<bridge-host>:8787/mcp
  ▼
wechatide-bridge-mcp（宿主机）
  ├─ cli 工具      → cli.bat / cli
  │                   └─ auto: 打开 9420（或 --auto-port）并等待就绪
  └─ wechatide 工具 → wechatide CLI

automator 从客户端连接：
  ws://<bridge-host>:9420
```

bridge 端口（8787）和自动化端口（9420）是两个端口：前者走 MCP，后者走 automator 的 WebSocket。

## 前提

- bridge 运行在能执行这两个 CLI 的主机上；CLI 必须能驱动该主机上的开发者工具。
- 宿主机已安装微信开发者工具，并已登录；在「设置 → 安全设置」中开启服务端口与 CLI/HTTP 调用。
- 客户端能访问 bridge 的监听地址和自动化端口。
- 项目路径必须是 **bridge 宿主机可见的绝对路径**：Windows 如 `C:\work\app`，Linux/macOS 如 `/work/app`。客户端容器内的路径不可用。

## 构建

```bash
go build -o wechatide-bridge-mcp .
# Windows
GOOS=windows GOARCH=amd64 go build -trimpath -o wechatide-bridge-mcp.exe .
```

技能文本通过 `go:embed` 编进二进制；修改 `wechatide-bridge-skills/` 下的文件后要重新构建。

## 运行

```bash
# Windows
wechatide-bridge-mcp.exe -listen 0.0.0.0:8787

# 显式指定路径（非默认安装、Linux/macOS、或使用 wrapper 时）
wechatide-bridge-mcp -listen 0.0.0.0:8787 \
  -cli-path "C:\Program Files (x86)\Tencent\微信web开发者工具\cli.bat" \
  -wechatide-path "C:\Program Files (x86)\Tencent\微信web开发者工具\wechatide.cmd"
```

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `-listen` | `0.0.0.0:8787` | 监听地址；客户端需要能访问 |
| `-cli-path` | Windows：开发者工具目录下的 `cli.bat`；其他系统：`cli` | 原生 CLI 路径 |
| `-wechatide-path` | Windows：开发者工具目录下的 `wechatide.cmd`；其他系统：`wechatide` | wechatide CLI 路径 |
| `-wechatide-client` | `wechatide-bridge-mcp` | `wechatide` 工具的默认 `client` |
| `-auto-port` | `9420` | `cli auto` 的默认自动化端口 |
| `-advertise-host` | 空 | `wsEndpoint` 中使用的主机名；空则取客户端访问 bridge 时的 Host |
| `-cli-timeout` | `120s` | 单次 `cli` 命令超时，也是 `auto` 等待端口的上限 |
| `-wechatide-timeout` | `120s` | 单次 `wechatide` 命令超时 |

### 关于 `-advertise-host`

`cli auto` 返回的 `wsEndpoint` 必须是 **客户端可达的地址**：

- 客户端在 Docker 里，通常用 `host.docker.internal` 访问宿主机；bridge 默认会从 MCP 请求的 Host 推导，一般不需要设置。
- 客户端在局域网另一台机器，用宿主机的局域网 IP 访问 bridge；同样会从请求 Host 推导。
- 如果客户端访问 bridge 用的地址和它连接自动化端口用的地址不同，显式设置 `-advertise-host`。

不要把它设成 `127.0.0.1`：在容器里那只指向容器自己。

## MCP 配置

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

健康检查：

```bash
curl http://host.docker.internal:8787/healthz
# {"autoPort":9420,"automationOpen":false,"ok":true}
```

## 工具

### `cli`

```json
{"name": "cli", "arguments": {"tool": "auto", "args": ["--project", "C:\\work\\app", "--auto-port", "9420"]}}
```

- `tool`（必填）：`auto`、`open`、`close`、`login`、`preview`、`upload`、`quit`。
- `args`（可选）：原样传给该子命令；命令结构就是 `cli <tool> <args...>`。
- `timeoutSeconds`（可选，1–600）：非 `auto` 命令的本次超时；默认用 `-cli-timeout`。

`auto` 特殊处理：

- `--project` 必填；`--auto-port` 可省略，省略时用 `-auto-port`。
- 其他 `auto` 参数（如 `--auto-account`）继续透传；`--trust-project` 会被拒绝，不透传。
- 幂等：端口已为同一项目打开时直接返回 `alreadyOpen: true`，不重复启动 CLI。
- 返回 `open`、`port`、`project`、`wsEndpoint`、`alreadyOpen`、`launched`、`elapsedMs`。

```json
{
  "open": true,
  "port": 9420,
  "project": "C:/work/app",
  "wsEndpoint": "ws://host.docker.internal:9420",
  "alreadyOpen": false,
  "launched": true,
  "elapsedMs": 4200
}
```

其他命令返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated`；非零 `exitCode` 作为工具错误返回，输出仍保留。

### `wechatide`

```json
{"name": "wechatide", "arguments": {"client": "Cursor", "tool": "open_project_window", "args": ["--project", "C:\\work\\app"]}}
```

- `client`（可选）：对应 wechatide 的 client 名；省略时用 `-wechatide-client`。
- `tool`（必填）：wechatide 工具名。
- `args`（可选）：原样传给该工具。
- `token`（可选）：CLI access token，以 `--token=<token>` 传入。
- `timeoutSeconds`（可选，1–600）：本次超时。

返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated`；参数错误、启动失败、超时是 Go error，非零退出码是工具错误。

## 工作流：跑 automator

1. 调 `cli` 的 `auto`，拿 `wsEndpoint`：

   ```json
   {"name": "cli", "arguments": {"tool": "auto", "args": ["--project", "C:\\work\\app"]}}
   ```

2. 在客户端连接：

   ```js
   const automator = require('miniprogram-automator')
   const miniProgram = await automator.connect({ wsEndpoint })
   ```

3. 执行测试。若 automator 关闭了自动化服务（连接断开、`/healthz` 的 `automationOpen` 为 `false`），重复第 1 步再 `connect`。

一个开发者工具实例同一时间只自动化一个项目。端口已为 A 打开时请求 B 会报错；先 `close` A、`miniProgram.close()` 或关闭窗口，再打开 B。需要真正并行时，使用多个开发者工具实例（独立安装副本、独立 user-data 目录、各自端口）和多个 bridge 实例。

## 技能

`wechatide-bridge-skills/` 是一个技能包，只有一个主入口 [`wechatide-bridge-skills/SKILL.md`](wechatide-bridge-skills/SKILL.md)：

| 路径 | 作用 | 入口 |
| --- | --- | --- |
| [`wechatide-bridge-skills/SKILL.md`](wechatide-bridge-skills/SKILL.md) | 主技能：这里能干嘛、两个转发器、按工作类型去哪找 | `/wechatide-bridge` |
| [`wechatide-bridge-skills/cli/SKILL.md`](wechatide-bridge-skills/cli/SKILL.md) | 原生 CLI 参考文档：`auto` 特判、选定子命令、自动化端口排障 | 主技能内引用 |
| [`wechatide-bridge-skills/wechatide/SKILL.md`](wechatide-bridge-skills/wechatide/SKILL.md) | wechatide 参考文档（25 个文件） | 主技能内引用 |

安装时把整个 `wechatide-bridge-skills/` 目录作为一个技能安装：

```bash
mkdir -p ~/.dsh/skills
mkdir -p ~/.dsh/skills/wechatide-bridge
cp -r wechatide-bridge-skills/. ~/.dsh/skills/wechatide-bridge/
```

只有主 `wechatide-bridge-skills/SKILL.md` 设置了 `disable-model-invocation: true`：不会自动进入模型 catalog，需要用户用 `/wechatide-bridge` 手动调用。`cli/`、`wechatide/` 是主技能内的参考文档，不是独立技能入口。

## 技能工具与 resources

| 技能组 | MCP 工具 | 文件数 | resources |
| --- | --- | --- | --- |
| wechatide-bridge | `wechatide_bridge_skill` | 1 | `wechatide-bridge://skill/<path>` |
| cli | `cli_skill` | 1 | `cli://skill/<path>` |
| wechatide | `wechatide_skill` | 25 | `wechatide://skill/<path>` |

- 工具不传 `path` 时列出该组全部文件；传相对路径读取内容，例如 `{"path":"SKILL.md"}`、`{"path":"skills/automator/SKILL.md"}`。
- 三组共 27 个文件，每个文件同时注册为 MCP resource。
- `wechatide` 组来自上游技能包，25 个文件结构与上游一致；根 `SKILL.md` 删除了不再使用的 `name`/H1，文档里的直接 CLI 调用改为 bridge 的 `wechatide` MCP JSON，其余正文保留。
- `cli` 与 `wechatide` 是主技能内的参考文档；只有主 `wechatide-bridge-skills/SKILL.md` 是技能入口。
- 给 `cli` 组加文件只需放进 `wechatide-bridge-skills/cli/` 并重新构建，不会影响 `wechatide`。
- `wechatide` 参考里的 installer node 脚本、`project-config` 本地文件编辑不是 CLI 调用，bridge 不转发；这些步骤要在宿主机执行或由用户完成。

## 排障

| 现象 | 处理 |
| --- | --- |
| 客户端连不上 8787 | bridge 是否监听 `0.0.0.0`；防火墙/安全组是否放行；`curl http://<bridge-host>:8787/healthz` |
| `cli` 报 CLI 不存在 | 用 `-cli-path` 指向 `cli.bat` / `cli` 的实际路径；确认 bridge 进程有权限执行 |
| `wechatide` 报 CLI 不存在 | 用 `-wechatide-path` 指向 `wechatide.cmd` / `wechatide` |
| `cli auto` 超时 | 宿主机开发者工具是否登录；安全设置是否开启 CLI/HTTP 调用；项目是否能正常打开（有无阻塞弹窗）；`-cli-timeout` 是否太短 |
| automator 连接被拒 | 端口没开或被关闭：再调 `cli auto`；确认客户端能访问宿主机自动化端口；`wsEndpoint` 主机名是否可达 |
| 项目路径不可访问 | 传宿主机路径；Windows 路径用 `C:\...`，不要传容器挂载路径 |
| `auto` 报 already open for project | 端口属于另一个项目：先 `close` 或关闭那个项目；或换 IDE 实例 |
| `simulator launch failed` | 同一 IDE 实例多个项目争抢自动化资源：只保留一个项目，或改用多实例 |
| 技能改动没生效 | 技能是 `go:embed` 的，重新构建并重启 bridge |

## 安全

bridge 没有鉴权。能访问 8787 的客户端可以：

- 执行上述 `cli` 子命令（包括 `upload`、`quit` 等）；
- 执行 `wechatide` 的任意工具（包括项目删除、云函数部署、云数据库写入等）。

只在可信网络中使用，或在前置代理上加认证。不要把 8787 直接暴露到公网。
