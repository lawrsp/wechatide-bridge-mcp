---
name: webridge
disable-model-invocation: true
description: "Use when you are on a client machine (Docker/WSL container or another host on the LAN) and need to drive WeChat DevTools on the host where it is installed. webridge is the command-line client: `webridge automator ...` opens the automation port, `webridge sync_* ...` runs project window, login, preview, upload and quit operations, and `webridge <tool> ...` runs the remaining business functions. Read this skill first; it contains every command and the routing rules."
version: 0.3.11
---

# webridge

> 手动入口：`/webridge`。你运行在客户端；bridge 运行在宿主机。所有命令都是 `webridge ...`，不要在客户端本地执行 `cli` / `wechatide`。

## 这是什么

`webridge` 既是宿主机的 bridge 服务端，也是它的命令行客户端：

- 宿主机：`webridge serve` 启动 MCP 服务（默认 `0.0.0.0:8787`）。
- 客户端：`webridge <command> [args...]` 通过 MCP 转发一次调用。

| 你要做的事 | 命令 | 详细文档 |
| --- | --- | --- |
| 打开自动化端口 | `webridge automator --project ...` | 本文「automator 与 sync_*」 |
| 项目窗口、登录、预览、上传、退出 | `webridge sync_open` / `sync_close` / `sync_login` / `sync_preview` / `sync_upload` / `sync_quit` | 同上 |
| 其他业务功能 | `webridge <tool> [args...]`，如 `check_wechatide_status`、`open_project_window`、`login`、`upload`、`automation_navigate` | 本文「业务功能」 |
| 读文档 | `webridge skill list` / `webridge skill read <path>` | 本页 |
| 探活 | `webridge health` | 本页 |
| 启动服务 | `webridge serve` | 本页 |

同步命令统一 `sync_` 前缀；`automator` 单独命名；其余命令名就是功能名。

## 开始之前

- 客户端只需要 `webridge` 二进制和 bridge 地址；服务端由宿主机启动。
- 连接地址：`--server`（放在命令前）或环境变量 `WEBRIDGE_SERVER`，默认 `http://127.0.0.1:8787/mcp`。
- 宿主机绝对路径：`--project "C:\work\app"` 这类参数是宿主机上的路径，客户端容器内路径不可用。
- 可选探活：`webridge health`，返回 `{"ok":true,"autoPort":9420,"automationOpen":false}`。

## 常用示例

```bash
# 打开自动化端口，wsEndpoint 直接给 miniprogram-automator
webridge automator --project "C:\work\app"

# 状态与开窗
webridge check_wechatide_status --skill-version 0.3.11
webridge open_project_window --project "C:\work\app"

# 登录、上传
webridge login --type image
webridge upload --project "C:\work\app" --upload-version 1.0.0 --desc "build 42"

# 跨主机
webridge --server http://192.168.1.10:8787/mcp health
```

## 命令规则

- `webridge <command> [args...]`：命令只有一个字段，后面全是参数。
- 同步命令：`automator`（打开自动化端口）、`sync_open`、`sync_close`、`sync_login`、`sync_preview`、`sync_upload`、`sync_quit`。
- 其他命令名就是功能名；完整列表见 `wechatide/references/tool-index.md`，或 `webridge skill read wechatide/references/tool-index.md`。
- 输出默认 JSON；`exitCode`、`stdout`、`stderr`、`wsEndpoint`、`taskId` 等字段由宿主机返回。
- `webridge` 自己的选项：`--client`、`--token`、`--timeout`，可放在命令后任意位置；`--` 之后不再解析，全部透传。

## automator 与 sync_*

> `automator` 和 `sync_*` 在宿主机上操作开发者工具。你只需要发命令，不需要在客户端安装或运行开发者工具。

### 何时使用

- 你在客户端跑 `miniprogram-automator`，微信开发者工具在宿主机上。
- 需要打开、复用或重新打开自动化端口。
- 需要开窗、登录、预览、上传或退出。

不适用：`webridge serve` 没有运行。

### 前提

- 宿主机已运行 `webridge serve`，客户端能访问它的 MCP 地址（默认 `http://<bridge-host>:8787/mcp`）。
- 项目路径必须是 **宿主机能访问的绝对路径**（Windows 如 `C:\work\app`，Linux/macOS 如 `/work/app`）；Docker 容器内路径宿主机看不到。
- 宿主机上的开发者工具需要已登录，并在「设置 → 安全设置」中开启服务端口和 CLI/HTTP 调用。

可选探活：

```bash
webridge health
# {"ok":true,"autoPort":9420,"automationOpen":false}
```

### 命令形状

```bash
webridge automator --project "C:\work\app" [--auto-port 9420]
webridge sync_<command> [args...] [--timeout N]
```

- `automator`：打开/复用自动化端口，`--project` 必填。
- `sync_<command>`：`sync_open`、`sync_close`、`sync_login`、`sync_preview`、`sync_upload`、`sync_quit`。
- `args`：该操作的参数，例如 `--project "C:\work\app"`。
- `--timeout N`：超时秒数，1–600，默认 300；`automator` 等端口的时间由服务端配置控制。
- 返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated`；非零 `exitCode` 时 `webridge` 也用同样退出码退出。
- 不确定某个命令支持哪些参数时，加 `--help` 查看：
  ```bash
  webridge sync_preview --help
  ```

### `automator`：打开/复用自动化端口

**用途**：让开发者工具打开项目并开启自动化 WebSocket 端口，供 `miniprogram-automator` 连接。它会等待端口真正可连接，是唯一带“就绪等待”的命令。

**调用**：

```bash
webridge automator --project "C:\work\app"
```

**参数**：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `--project` | 是 | 宿主机上的项目绝对路径 |
| `--auto-port` | 否 | 自动化端口，省略时用默认端口（9420） |
| `--auto-account` | 否 | 指定自动化使用的账号 |

`--trust-project` 会被拒绝（安全原因）。

**返回**：

```json
{
  "open": true,
  "port": 9420,
  "wsEndpoint": "ws://<bridge-host>:9420",
  "project": "C:\\work\\app",
  "alreadyOpen": false,
  "launched": true,
  "elapsedMs": 4200
}
```

**注意**：

- `wsEndpoint` 是给客户端 `automator.connect()` 用的地址；不要在客户端用 `127.0.0.1:9420`。
- 幂等：同一项目、同一端口已经打开时直接返回 `alreadyOpen: true`，不会重复打开。
- 一个开发者工具实例同一时间只自动化一个项目。端口已为 A 打开时请求 B 会报错；先 `sync_close` A 或 `miniProgram.close()`，再打开 B。
- `alreadyOpen` 且 `project` 为空时，无法验证端口属于谁；连接后先做一次项目特有断言。

连接示例（在客户端执行）：

```js
const automator = require('miniprogram-automator')
const miniProgram = await automator.connect({ wsEndpoint })
```

连接断开、`webridge health` 的 `automationOpen` 为 `false`，或 automator 关闭了服务时，再调用一次 `automator`，然后重新 `connect`。

### `sync_open`：打开项目窗口

**用途**：在宿主机上打开一个项目窗口。它只负责开窗，不等待自动化端口。

```bash
webridge sync_open --project "C:\work\app"
```

**参数**：`--project`（必填，宿主机绝对路径）。

**注意**：如果下一步要跑 automator，通常直接用 `automator`（它会开窗并开端口），不必先 `sync_open`。

### `sync_close`：关闭项目窗口

**用途**：关闭宿主机上的项目窗口。

```bash
webridge sync_close --project "C:\work\app"
```

**参数**：`--project`（必填，宿主机绝对路径）。

**注意**：关闭窗口可能同时关闭它的自动化端口；需要继续测试时再调用 `automator`。只想断开 automator 连接而不关窗口时，用 `miniProgram.disconnect()`，不要误用 `sync_quit`。

### `sync_login`：登录开发者工具

**用途**：触发宿主机上开发者工具的登录流程，通常是输出二维码，由用户在宿主机侧扫码。

```bash
webridge sync_login
```

**参数**：无必填参数；不同版本可能支持 `--qr-format` / `--qr-output`，可先 `webridge sync_login --help` 确认。

**注意**：`sync_login` 返回 `exitCode` 不代表已经扫码成功。需要把二维码图片直接返回、或异步等待扫码结果时，用 `login`（见「业务功能」），它会返回 `taskId` 并支持 `--type image`。

### `sync_preview`：生成预览二维码

**用途**：在宿主机上编译项目并生成预览二维码，供真机扫码预览。预览不等于上传体验版。

```bash
webridge sync_preview --project "C:\work\app"
```

**常用参数**：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `--project` | 是 | 宿主机项目绝对路径 |
| `--qr-format` | 否 | 二维码输出形式，如 `terminal`、`image`、`base64` |
| `--qr-output` | 否 | 二维码图片输出到宿主机上的某个路径 |

**注意**：只需要“看一眼”而不需要自动化时，也可以用 `auto_preview` / `create_preview_qrcode`。

### `sync_upload`：上传体验版

**用途**：把宿主机上的项目上传为体验版。

```bash
webridge sync_upload --project "C:\work\app" --version 1.0.0 --desc "test build"
```

**常用参数**：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `--project` | 是 | 宿主机项目绝对路径 |
| `--version` | 通常是 | 上传版本号，如 `1.0.0` |
| `--desc` | 通常是 | 版本描述/备注 |

**注意**：上传前通常需要登录；如果提示未登录，先 `sync_login`。`upload` 用的是 `--upload-version`，参数名不同。

### `sync_quit`：退出开发者工具

**用途**：退出宿主机上的微信开发者工具。

```bash
webridge sync_quit
```

**注意**：`sync_quit` 会关闭开发者工具及其所有项目窗口和自动化端口；只应在确实要结束会话时使用。不要用 `sync_quit` 代替 `sync_close` 来切换单个项目。

### 结果与错误

| 情况 | 表现 | 处理 |
| --- | --- | --- |
| 命令成功 | `exitCode: 0` | 读 `stdout` |
| 命令失败 | 非零 `exitCode`，`webridge` 以同样退出码退出 | 先读 `stderr` / `stdout`，不要盲目重试 |
| 输出过长 | `truncated: true` | 只看末尾关键信息；需要完整输出时缩小命令范围 |
| 超时 | `webridge` 返回超时错误 | 宿主机上的操作可能仍在进行；先确认端口/进程，再决定是否重试 |

### 规则

- 你在客户端，命令由 `webridge` 在宿主机执行；不要把宿主机路径换成本地容器路径。
- 一个开发者工具实例同一时间只自动化一个项目；单个服务不支持多项目并发。真要并行，需要多个开发者工具实例（独立安装副本、独立 user-data 目录、各自端口）和多个服务实例。
- 端口已为 A 打开时请求 B 会报错；先关闭 A，再打开 B。
- 错误会附带截断后的输出，先读它再重试；不要对同一错误盲目循环调用。

### 排障

| 现象 | 处理 |
| --- | --- |
| `connect ECONNREFUSED` / 连接超时 | 自动化端口没开或已关闭：`webridge automator`；确认宿主机防火墙放行 `wsEndpoint` 的端口 |
| 连不上 8787 | `webridge serve` 是否监听 `0.0.0.0`；客户端到宿主机的网络/端口是否可达 |
| `project path ... not accessible` | 传宿主机路径，不要传客户端容器路径 |
| 提示未登录 | `webridge sync_login`，让用户在宿主机扫码；或让用户在宿主机开发者工具里登录 |
| `already open for project ...` | 端口已被另一个项目占用：先关闭那个项目，或改用另一个 IDE 实例 |
| `simulator launch failed` | 同一 IDE 实例有多个项目在抢自动化资源：只保留一个项目，或改用多实例 |

## 业务功能

### 用途

这些功能覆盖微信开发者工具工作流；实际调用统一走 `webridge` 命令。**小程序与小游戏同等适用**（除非某工具参数或说明明确限定类型）。当前项目已明确是微信小程序或小游戏时，也应使用本文档。

日常业务会话：默认假设服务已可用，需要时先调 `check_wechatide_status`（见下方门禁），再进对应 scene。**不要**每个业务会话开头先跑安装检查。

**应使用**：小程序/小游戏的编译、预览、上传、登录、项目管理与 `project.config.json`；页面自动化与验证；运行时/截图/日志排查；云环境与云函数；以及下载、安装或更新微信开发者工具。

**不应使用**：通用编码辅助；与小程序/小游戏无关的桌面自动化；任意 shell / 未注册工具调用。

### Skill 安装时检查（首次必须）

下列任一成立时，**先**完成安装诊断，再调任何业务 `webridge` 命令：本技能 **首次安装 / 首次导入到 agent**；用户说「安装 skill / 配置 wechatide」；任意时刻 `webridge` 命令返回开发者工具不可用。

命令、返回分支与软链处理 → [运行前检查 · Skill 安装时检查](wechatide/references/environment-readiness.md#skill-安装时检查)；下载/更新流程 → `wechatide/skills/installer/SKILL.md`。

### 运行前门禁（必须）

所有功能调用都通过 `webridge` 转发；`webridge serve` 运行在宿主机上，客户端不需要本地安装开发者工具。

需要 `wechatide` 时按下面做；完整规则见 [运行前检查](wechatide/references/environment-readiness.md)。

0. 若属「Skill 安装时检查」触发条件 → **先**完成安装诊断，再继续
1. 本会话尚未检查过：
   ```bash
   webridge check_wechatide_status --skill-version 0.3.11 --client <clientName>
   ```
   → 按运行前检查处理返回。**可继续业务**仅当：`versionRelation` 为 `equal` / `agent_ahead`，且 `loginExpired: false`（再按第 3 步处理 token）
2. 若上一步（或任意 `webridge` 调用）返回开发者工具不可用 → 安装诊断；能正常返回时不要主动跑
3. Token：`webridge` 走可选令牌，未配置则不验；仅当 `cliTokenRequired` / 兼容字段 `tokenRequired` 为 true 或返回 `cli_token_required` 时才用 `--token` 传令牌（复用已记 token，否则问用户）。不需要 MCP Token。禁止猜 / 翻本地

跳过：`installer`、`project-config`。用户要下载/安装/更新可直接进 `installer`。

### 异步任务（全局）

任意工具返回 `pending + taskId` 时，统一按 [异步任务与轮询](wechatide/references/async-task-polling.md) 处理——**各 scene 不再重复说明**：

- **仅** `login` / `auth`：先提醒用户，再**主动轮询**（会阻塞后续）
- **其他**（上传、删除、云写、预览确认等）：提醒用户在开发者工具内确认 + 写 `pendingTask`，**不要**主动轮询；用户继续前先查旧 `taskId`，勿直接重发

### 调用方式

```bash
webridge <toolName> --project "C:\work\app" --client Cursor
```

- `--client`：当前 agent 产品简称（如 `CodeBuddy`、`Cursor`），须与授权弹窗一致，同一会话内不变；省略时用服务端的 `-wechatide-client`
- `<toolName>`：下划线工具名；勿编造，先查 [tool-index](wechatide/references/tool-index.md)，或 `webridge <toolName> --help`
- `--token` / clientName 细则 → [运行前检查](wechatide/references/environment-readiness.md)
- `--project` 等需要路径的参数，使用宿主机上的绝对路径；
- 参数类型是 `object`/`array` 可用 JSON 或 `--<field>-file` 指定一个本地绝对路径

共享工具以 tool-index **主归属**为准；次要 scene 仅可按本 scene 文档调用，勿跨 scene 随便混用：

| 工具 | 主归属 | 说明 |
|------|--------|------|
| `automation_runtime_info` | initializer | automator / debugger 可只读取上下文，勿当「开窗」替代 |
| `automation_wx_api` | debugger | 自动化流程内 mock/调用可在 automator |
| `simulator_screenshot` | debugger | **唯一推荐截图**（参数见 `--help`） |
| `simulator_refresh` / `build_npm` | compiler | debugger 可借用刷新，勿无差别反复刷 |
| `polling_task_result` | 通用 | 任意 scene 查询需要用户交互的 toolCall 最终结果 |

完整主归属以 [tool-index](wechatide/references/tool-index.md) 的 scene 列为准（多 scene 时第一项为主）。

### 路由

| 用户意图 | Scene |
|----------|--------|
| 下载、安装或更新微信开发者工具；本 skill 首次安装/导入后的安装诊断；`webridge` 调用不了经诊断需安装/更新；`agent_ahead` 后遇到明确版本兼容 blocker；macOS DMG 需补 `wechatide` 软链 | `wechatide/skills/installer/SKILL.md` |
| 从零创建小程序/小游戏项目（目录 + 配置 + 导入列表；**非**独立 scene） | `wechatide/wechatide-tools/references/create-project-guide.md` |
| 打开/关闭项目窗口、登录、AppID、运行时上下文 | `wechatide/skills/initializer/SKILL.md` |
| 项目列表查询 / 导入 / 从列表删除、代码片段分享 / 导入（不开窗口） | `wechatide/skills/project-manager/SKILL.md` |
| 改 `project.config.json`（修改基础库版本、域名校验、热重载、编译开关等，不调 webridge） | `wechatide/skills/project-config/SKILL.md` |
| 编译页面、单文件编译、构建 npm、刷新模拟器 | `wechatide/skills/compiler/SKILL.md` |
| 预览、二维码、上传体验版（预览优先 `auto_preview`；可不打开窗口） | `wechatide/skills/previewer/SKILL.md` |
| 点击、输入、滚动、页面断言、自动化脚本 | `wechatide/skills/automator/SKILL.md` |
| console / network / 截图取证 / 状态诊断 | `wechatide/skills/debugger/SKILL.md` |
| 云环境、云函数、云数据库、云存储、消息推送 | `wechatide/skills/cloudbase-operator/SKILL.md` |
| 小程序地图组件 / 腾讯位置服务 API | 外部 skill：`tencentmap-miniprogram-skill`（前端）/ `tencentmap-webservice-skill`（后端）——本包不处理，需触发主动下载；详见 [map-skill-index](wechatide/references/map-skill-index.md) |

选择原则：按**当前主目标**进一个 scene；不要跨 scene 混用原子工具。多目标时先完成 blocker，再移交。

### 跨 scene 移交（必须）

切换 scene / 走完 create-project 后，带上下列上下文（可写入回复，勿丢）：

| 字段 | 要求 |
|------|------|
| `nextScene` | 目标 scene 名，或 `create-project-guide` / 结束 |
| `project` | 已有项目时必填：本地绝对路径 |
| `confirmed` | 已确认事实（如已登录、`versionRelation` 及兼容性风险、窗口已开、appid、env、当前页） |
| `blocker` | 未决项；无则省略 |
| `pendingTask` | 有未完成异步任务时必填：`taskId`、原工具名、非敏感参数摘要、最后状态；后续不得直接重发原操作 |
| 附加 | 见目标 scene「移交」表（页面、选择器、env 等） |

下一 scene：**不要**重复 `check_wechatide_status`；**不要**无故 `open_project_window`（除非 `confirmed` 表明窗口未开且目标需要窗口）。

### 标准工作流

1. 识别目标并路由（见上表）：
   - 只改项目配置 → `project-config`（跳过门禁）
   - 从零创建 → `create-project-guide.md`（本地目录/配置可先做；**第一次**调用 `wechatide` 前完成门禁）
   - 管理项目列表或分享 / 导入代码片段 → `project-manager`
   - 预览 / 上传 → `previewer`（可不打开项目窗口）
   - 编译 / 调试 / 自动化 → `initializer` 开窗后再进对应 scene
2. 目标需要 `wechatide` 时：若属 Skill 首次安装/导入 → 先安装诊断；否则先直接调用（见 [运行前检查](wechatide/references/environment-readiness.md)）；**日常业务不要**无故先跑安装检查
3. 有匹配的 `pendingTask` 时先查旧 `taskId`，不得直接重发原操作

### 交互与失败

异步任务 → [异步任务与轮询](wechatide/references/async-task-polling.md)（规则见上方「异步任务（全局）」）。安全边界 → [approval-policy.md](wechatide/references/approval-policy.md)。

执行失败：原样抛出错误，不要吞掉或猜测修复。`PROJECT_PATH_NOT_FOUND` / `PROJECT_CONFIG_JSON_ERROR` / `APPID_ERROR` 见 [project-tool-error-guide.md](wechatide/wechatide-tools/references/project-tool-error-guide.md)（勿改成调用前预检）。各 scene「失败快表」只补充本场景特有处理。

### 参考

- 工具索引（含主归属）：[references/tool-index.md](wechatide/references/tool-index.md)
- 运行前检查（可用状态 / 安装诊断）：[references/environment-readiness.md](wechatide/references/environment-readiness.md)
- 异步任务与轮询：[references/async-task-polling.md](wechatide/references/async-task-polling.md)
- 工具注册表：`wechatide/wechatide-tools/references/tools.yaml`（按需读单工具，勿整文件灌入）
- `--project` 配置/appid 错误：`wechatide/wechatide-tools/references/project-tool-error-guide.md`
- 创建项目：`wechatide/wechatide-tools/references/create-project-guide.md`
- 地图外部 skill：`tencentmap-miniprogram-skill` / `tencentmap-webservice-skill`，索引见 `wechatide/references/map-skill-index.md`

## 服务端（宿主机）

```bash
webridge serve -listen 0.0.0.0:8787 \
  -cli-path "C:\Program Files (x86)\Tencent\微信web开发者工具\cli.bat" \
  -wechatide-path "C:\Program Files (x86)\Tencent\微信web开发者工具\wechatide.cmd"
```

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `-listen` | `0.0.0.0:8787` | 监听地址；客户端需要能访问 |
| `-cli-path` | Windows 标准 `cli.bat`；其他系统 `cli` | 原生开发者工具 CLI |
| `-wechatide-path` | Windows 标准 `wechatide.cmd`；其他系统 `wechatide` | wechatide CLI |
| `-wechatide-client` | `webridge` | wechatide 调用的默认 `client` |
| `-auto-port` | `9420` | `automator` 的默认自动化端口 |
| `-advertise-host` | 空，取 MCP 请求的 Host | `wsEndpoint` 中给客户端使用的主机名 |
| `-cli-timeout` | `120s` | 单次 `cli` 命令/端口等待超时 |
| `-wechatide-timeout` | `120s` | 单次 wechatide 命令超时 |

所有路径都是 **宿主机路径**。`-advertise-host` 在 Docker 下通常设成 `host.docker.internal` 或宿主机局域网 IP。

## 技能与参考文件

- 本文件就是唯一入口：`webridge` 命令、`automator`/`sync_*` 命令详解、业务功能规则与路由都在上面。
- `wechatide/` 下是 wechatide 的详细参考（24 个文件）：工具索引 `wechatide/references/tool-index.md`、运行前检查 `wechatide/references/environment-readiness.md`、各 scene 在 `wechatide/skills/<scene>/SKILL.md`。
- 通过 MCP 也可以读取整份技能（资源工具，不产生额外技能入口）：`webridge_skill` / `webridge://skill/<path>`，共 25 个文件。

## 边界

- `webridge serve` 没有鉴权；能访问 8787 的客户端可以在宿主机执行所有已支持命令。
- `webridge` 只负责转发，不替调用方决定项目、端口或登录状态。
- installer 的 `node` 脚本、`project-config` 本地文件编辑不是 `webridge` 命令，不在转发范围；这些步骤需要宿主机侧完成，或由用户处理。
- 自动化端口与 MCP 端口是两个端口：8787 用于 MCP，9420（或 `automator --auto-port`）用于 automator 的 WebSocket。
