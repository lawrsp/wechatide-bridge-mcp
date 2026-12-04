---
name: initializer
description: >-
  准备微信开发者工具环境与会话：查询状态、扫码登录、打开/关闭项目窗口、退出工具、
  获取 AppID、读取运行时上下文。用户说连接、登录、打开项目、接管项目、有哪些 AppID、
  退出开发者工具时使用。不负责编译、预览、自动化或云操作。
---

# initializer

## 用途

开发前的基础初始化：确认工具可用与登录态，准备项目窗口和关键上下文，然后把控制权交给目标功能 skill。

本 skill 使用统一命令面；你只需要发功能命令，不需要关心底层实现。

## 命令

| 意图 | 命令 | 说明 |
|------|------|------|
| 查状态、登录态、版本关系 | `check_wechatide_status` | 只读；会话首次进入需要开发者工具的功能时先执行一次 |
| 扫码登录 | `login` | 返回 `taskId`；`--type image` 直接返回二维码图片 |
| 同步登录 | `sync_login` | 返回 `exitCode` / `stdout` / `stderr`；不返回 `taskId` |
| 客户端授权 | `auth` | 需要用户在客户端侧完成授权；返回 `pending + taskId` 时主动轮询 |
| 打开项目窗口 | `open_project_window` | 默认 `liteMode`（仅模拟器）；需要编辑器/调试器时用 `fullMode` |
| 同步打开项目窗口 | `sync_open` | 返回 CLI 输出；不返回窗口 ID |
| 关闭项目窗口 | `close_project_window` | 只关窗口，不等于退出工具 |
| 同步关闭项目窗口 | `sync_close` | 返回 CLI 输出；只关窗口 |
| 退出开发者工具 | `quit` | 结束整个工具会话 |
| 同步退出开发者工具 | `sync_quit` | 返回 CLI 输出；结束整个工具会话 |
| 可用 AppID | `get_user_appids` | 可按小程序/小游戏过滤 |
| 当前页、页栈、运行时信息 | `automation_runtime_info` | 只读；用 `--action pageStack\|currentPage\|systemInfo` 选择内容；本 skill 为主归属 |
| 查询异步任务结果 | `polling_task_result` | 通用；登录后主动轮询也用它 |

精确参数和返回字段以 [references/tools.yaml](../references/tools.yaml) 或命令后的 `--help` 为准（`auth` 无业务参数）；全部命令索引见 [references/command-index.md](../references/command-index.md)。

## 示例

```bash
# 会话首次状态检查；--skill-version 取本技能根 SKILL.md 的 version
webridge check_wechatide_status --skill-version 0.3.11 --client <clientName>

# 登录：把二维码图片直接交给 agent
webridge login --type image --client <clientName>

# 客户端授权（仅在需要时）
webridge auth --client <clientName>

# 只开模拟器窗口
webridge open_project_window --project "C:\work\app" --client <clientName>

# 需要编辑器、模拟器和调试器时
webridge open_project_window --project "C:\work\app" --window-mode fullMode --client <clientName>

# 可用 AppID
webridge get_user_appids --type miniprogram --client <clientName>

# 关闭单个项目窗口；结束整个工具会话才用 quit
webridge close_project_window --project "C:\work\app" --client <clientName>
webridge quit --client <clientName>
```

`--client` 是当前 agent 产品简称，须与授权弹窗一致，同一会话内保持不变；省略时用服务端的默认值。

## 登录、授权与异步

`login` 返回 `pending + taskId` 只表示二维码已就绪，不代表已经登录。`auth` 处理客户端侧授权；它和 `login` 是仅有的两个需要主动轮询的会话命令。

1. 先提醒用户在宿主机上的开发者工具里扫码。
2. 再按 [异步任务与轮询](../references/async-task-polling.md) 主动轮询；`login` 是少数必须主动轮询的任务之一。
3. 只有最终状态为 `success` 才能继续依赖登录/授权的步骤；`failed`、`cancelled`、`expired` 都不得当作已完成。

## 打开项目窗口

- `open_project_window` 负责开窗并返回窗口 ID；窗口已存在时直接复用，不重复打开。
- 默认 `liteMode` 只打开模拟器；需要编辑器、模拟器和调试器时显式传 `--window-mode fullMode`。
- 如果下一步是要跑自动化，通常直接用 `automator` skill 的自动化端口命令；它会开窗并打开端口，不必先手动开窗。
- 关闭窗口可能同时关闭该项目的自动化端口；需要继续测试时重新打开自动化端口。

### sync_open

同步打开项目窗口，等待命令结束并返回 CLI 输出。

```bash
webridge sync_open --project "C:\work\app"
```

参数：`--project` 必填，宿主机项目绝对路径。

返回：`exitCode`、`stdout`、`stderr`、`durationMs`、`truncated`；非零 `exitCode` 时 `webridge` 以同样退出码退出。需要窗口 ID 等结构化结果时用 `open_project_window`。

### sync_close

同步关闭项目窗口。

```bash
webridge sync_close --project "C:\work\app"
```

参数：`--project` 必填，宿主机项目绝对路径。返回 CLI 输出；只关窗口，不退出整个工具。

### sync_login

同步触发开发者工具登录流程。

```bash
webridge sync_login
```

无必填参数。返回 CLI 输出；不返回 `taskId`，也不会把二维码图片直接交给 agent。需要异步二维码或图片时用 `login`。

### sync_quit

同步退出开发者工具。

```bash
webridge sync_quit
```

无必填参数。返回 CLI 输出；会关闭工具及其所有项目窗口和自动化端口，只应在确实要结束会话时使用。

## 进入本 skill 时的门禁

- 如果本会话尚未完成可用状态检查，先按 [运行前检查](../references/environment-readiness.md) 执行一次；同一会话后续功能 skill 不重复检查。
- 如果调用返回开发者工具不可用、命令入口不存在或 `mustEnterInstaller: true`，停止业务命令，告知用户需要在宿主机安装或更新开发者工具；本技能包不处理安装。
- `project-config` 不需要本门禁。

## 边界

- 只准备环境与会话，不顺带做编译、预览、自动化、调试或云写操作。
- AppID、项目路径等未齐时，作为 blocker 输出，不要猜。
- `quit` 会关闭工具及其所有窗口和自动化端口；只应在确实要结束会话时使用，不要用它代替关闭单个项目窗口。

## 失败快表

| 情况 | 处理 |
|------|------|
| 项目路径、配置或 AppID 错误 | 按 [项目错误后置处理](../references/project-tool-error-guide.md) 修复后重试 |
| 登录已出码但状态仍为 `pending` | 继续按全局规则轮询；不要声称已登录 |
| 提示命令入口不存在 / 工具不可用 | 停止业务，告知用户安装/更新开发者工具；本技能包不处理安装 |
| 开窗失败且路径、配置无误 | 原样抛出错误；不要反复无差别开窗 |
| 窗口已开但上下文不对 | 先读 `automation_runtime_info`，确认当前页/页栈后再移交 |

## 移交

遵循根 SKILL 的「跨技能移交」，至少带上 `project` 和 `confirmed`（登录态、版本关系、窗口是否已开）。

| 目标 | 还需带上 |
|------|----------|
| automator | 当前/目标页、关键选择器或待验证结果；`confirmed` 含窗口已开 |
| debugger | 当前页、异常现象、可复现步骤或关键字；窗口已开 |
| compiler | 目标页或文件、是否需要构建 npm；窗口已开 |
| cloudbase-operator | AppID、云环境 ID、函数目录；增量部署还需相对变更路径 |
| previewer | `project`；通常不经本 skill，可直接预览 |

预览/上传通常不需要先打开项目窗口，直接走 `previewer`。
