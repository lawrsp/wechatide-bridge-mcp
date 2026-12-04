---
name: webridge
disable-model-invocation: true
description: "Use when you are on a client machine (Docker/WSL container or another host on the LAN) and need to drive WeChat DevTools on the host where it is installed. webridge exposes one unified command surface; this file is the overview, shared-rules and routing guide only. Concrete commands live in the functional skill directory selected here."
version: 0.3.11
---

# webridge

> 手动入口：`/webridge`。你运行在客户端；bridge 运行在宿主机。技能包只对外提供一套统一的 `webridge` 命令面，不区分 IDE 与 CLI，也不按底层实现拆分文档。

## 这是什么

`webridge` 既是宿主机上的 bridge 服务端，也是客户端的命令行入口：

- **宿主机**：启动 bridge 服务（默认 `0.0.0.0:8787`），负责把一次调用转发给本机的微信开发者工具。
- **客户端**：同一个二进制把一次功能调用转发到宿主机执行，返回退出码、标准输出、错误输出和结构化结果。
- **技能包**：本文件是总览与路由；每个功能目录下有独立的 `SKILL.md`，写清该功能的命令、参数、示例和失败处理；跨功能的共享规则集中在 `references/`。

客户端只需要二进制和 bridge 地址，不需要安装或运行微信开发者工具。

## 怎么读这个技能包

1. 本文件只负责“去哪里读”和“共同遵守什么”，不写具体命令。
2. 按下方「技能地图」选择**一个**功能 skill，进入对应目录的 `SKILL.md`。
3. 需要完整命令清单时读 [references/command-index.md](references/command-index.md)；需要精确参数时读 [references/tools.yaml](references/tools.yaml)。
4. 运行前检查、异步任务、安全边界、项目错误等跨功能规则，统一读 `references/`，功能 skill 不再重复定义。
5. 通过 bridge 的技能资源也可以读取本包任意文件，资源路径为 `webridge://skill/<path>`。

## 技能地图

| 目录 | 负责 | 典型意图 |
|------|------|----------|
| [initializer/](initializer/SKILL.md) | 环境与会话：状态、登录、项目窗口、退出、AppID、运行时上下文 | 连接开发者工具、登录、打开或接管项目、查可用 AppID、退出 |
| [project-manager/](project-manager/SKILL.md) | 项目列表与代码片段；从零创建项目 | 项目列表、导入项目、分享/导入代码片段、从列表移除、新建项目 |
| [project-config/](project-config/SKILL.md) | `project.config.json` / `project.private.config.json` 本地配置 | 关域名校验、热重载、ES6/增强编译、`miniprogramRoot`、`appid`、基础库 |
| [compiler/](compiler/SKILL.md) | 编译与模拟器刷新、构建 npm | 编译到某页、刷新模拟器、校验 WXML/WXSS、构建 npm |
| [previewer/](previewer/SKILL.md) | 预览、二维码、上传体验版 | 发到手机预览、生成预览二维码、上传代码/发布体验版 |
| [automator/](automator/SKILL.md) | 自动化端口与页面/画布自动化 | 打开自动化端口、点击、输入、滚动、导航、断言、生成脚本 |
| [debugger/](debugger/SKILL.md) | 运行时诊断与取证 | console/network 日志、截图、wx API 诊断、清缓存 |
| [cloudbase-operator/](cloudbase-operator/SKILL.md) | 云开发资源 | 云环境、云函数、云数据库、云存储、消息推送 |

## 路由规则

按**当前主目标**选择一个功能 skill；多目标时先完成阻塞项，再移交。

| 用户意图 | 去读 |
|----------|------|
| 从零创建小程序/小游戏项目（目录 + 配置 + 导入列表） | [project-manager/ 的创建指南](project-manager/references/create-project-guide.md) |
| 打开/关闭项目窗口、登录、AppID、运行时上下文 | [initializer/](initializer/SKILL.md) |
| 项目列表查询/导入/移除、代码片段分享/导入（不开窗口） | [project-manager/](project-manager/SKILL.md) |
| 只改 `project.config.json`、不改开发者工具状态 | [project-config/](project-config/SKILL.md) |
| 编译页面、单文件编译、构建 npm、刷新模拟器 | [compiler/](compiler/SKILL.md) |
| 预览、二维码、上传体验版 | [previewer/](previewer/SKILL.md) |
| 打开自动化端口、点击、输入、滚动、页面断言、自动化脚本 | [automator/](automator/SKILL.md) |
| console / network / 截图取证 / 状态诊断 | [debugger/](debugger/SKILL.md) |
| 云环境、云函数、云数据库、云存储、消息推送 | [cloudbase-operator/](cloudbase-operator/SKILL.md) |
| 小程序地图组件 / 腾讯位置服务 API | 本包不处理，见 [references/map-skill-index.md](references/map-skill-index.md) |

选择原则：

- 按主目标进一个功能 skill；不要跨 skill 随意混用原子命令。
- 只改本地配置时走 `project-config`，它不需要开发者工具在线。
- 预览/上传通常不需要先打开项目窗口；需要编译或调试时再经 `initializer` 开窗。
- 需要精确命令名、参数或返回字段时，以对应功能 skill 和 [references/command-index.md](references/command-index.md) 为准，不要凭记忆编造。

## 共享约定

### 连接与路径

- 客户端只需要 `webridge` 二进制和 bridge 地址；服务端由宿主机启动。
- 连接地址可用命令的全局选项或环境变量 `WEBRIDGE_SERVER` 指定，默认 `http://127.0.0.1:8787/mcp`。
- 项目路径、输出路径等参数都是**宿主机上的路径**；客户端容器内路径宿主机看不到。
- 连接是否正常可通过 bridge 的健康检查确认；自动化端口与 MCP 端口是两个端口。

### 运行前门禁

- 每个会话首次进入需要开发者工具的 skill 前，先完成一次可用状态检查；同一会话后续 skill 不重复检查。
- `project-config` 跳过该门禁；它只改本地文件。
- 如果任意调用返回开发者工具不可用、命令入口不存在或 `mustEnterInstaller: true`，停止业务命令，告知用户需要在宿主机安装或更新开发者工具；**本技能包不提供安装/更新流程**。
- 版本关系、登录态、CLI 访问令牌的完整处理分支见 [references/environment-readiness.md](references/environment-readiness.md)。

### 异步任务

- 任意功能返回 `pending + taskId` 时，不要把“已发起”当成成功。
- 仅登录/客户端授权类任务需要主动轮询；其他异步写操作只提醒用户在开发者工具内确认，并保留 `pendingTask`。
- 准备重发同一写操作前，先查旧 `taskId`；旧任务未进入明确终态时不得重发。
- 完整轮询与恢复规则见 [references/async-task-polling.md](references/async-task-polling.md)。

### 安全与交互

- 只调用已注册命令；不根据口述编造命令名或参数。
- 上传、删除、云写、部署等有副作用的操作，必须得到用户明确确认。
- 不绕过需要用户完成的交互；扫码完成前不得声称已登录。
- 完整边界见 [references/approval-policy.md](references/approval-policy.md)。

### 失败处理

- 执行失败时原样抛出错误，不要吞掉或猜测修复。
- 带项目路径的调用遇到路径、配置或 AppID 错误时，按 [references/project-tool-error-guide.md](references/project-tool-error-guide.md) **后置**修复再重试；不要改成调用前预检。
- 各功能 skill 的“失败快表”只补充本功能特有的处理。

### 跨技能移交

切换功能 skill，或从创建项目指南进入目标 skill 时，带上以下上下文：

| 字段 | 要求 |
|------|------|
| `nextSkill` | 目标功能目录名；结束则写“结束” |
| `project` | 已有项目时必填：宿主机绝对路径 |
| `confirmed` | 已确认事实，如登录态、版本关系、窗口是否已开、AppID、云环境、当前页 |
| `blocker` | 未决项；没有则省略 |
| `pendingTask` | 有未完成异步任务时必填：`taskId`、原命令、非敏感参数摘要、最后状态 |

下一个 skill **不要**重复可用状态检查；也**不要**无故重新打开项目窗口，除非 `confirmed` 明确显示窗口未开且目标需要窗口。

## 标准工作流

1. 识别当前主目标，按「路由规则」选择一个功能 skill。
2. 判断是否需要运行前门禁；只改配置时跳过门禁。
3. 读取该功能 skill 的 `SKILL.md`，按其中的统一命令执行。
4. 有匹配的 `pendingTask` 时先查旧任务，不要直接重发原操作。
5. 主目标完成或需要切换时，按「跨技能移交」交接；结束则给出结果摘要。

## 边界

- bridge 服务没有鉴权；能访问端口的客户端可以在宿主机执行所有已支持命令。只在可信网络中使用，或在前置代理上加认证。
- `webridge` 只负责转发，不替调用方决定项目、端口、登录状态或云环境。
- `project-config` 的本地文件编辑不是 `webridge` 转发命令，必须在能访问项目文件的环境执行。
- 如果 agent 只运行在客户端容器、看不到项目路径，应把步骤交给能访问项目文件的一方或用户，不要假装已写入，也不要把容器内路径当成宿主机路径。
- 本技能包不提供微信开发者工具的下载、安装或更新流程；需要时由用户在宿主机处理。
- 自动化端口与 MCP 端口分离：MCP 端口用于命令转发，自动化端口用于 `miniprogram-automator` 的 WebSocket。
- 地图组件与腾讯位置服务 API 由外部 skill 处理；本包只负责开发者工具侧动作。

## 文件索引

| 路径 | 内容 |
|------|------|
| [references/command-index.md](references/command-index.md) | 按功能分组的完整命令索引 |
| [references/tools.yaml](references/tools.yaml) | 命令参数与返回字段注册表 |
| [references/environment-readiness.md](references/environment-readiness.md) | 运行前检查、版本关系、CLI 令牌 |
| [references/async-task-polling.md](references/async-task-polling.md) | 异步任务、轮询、恢复与重发 |
| [references/approval-policy.md](references/approval-policy.md) | 权限、登录、结果记录与安全边界 |
| [references/project-tool-error-guide.md](references/project-tool-error-guide.md) | 项目路径 / 配置 / AppID 错误后置处理 |
| [references/map-skill-index.md](references/map-skill-index.md) | 地图相关外部 skill 索引 |
