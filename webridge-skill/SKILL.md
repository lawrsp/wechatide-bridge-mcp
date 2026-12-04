---
name: webridge
disable-model-invocation: true
description: "Use when you are on a client machine (Docker/WSL container or another host on the LAN) and need to drive WeChat DevTools on the host where it is installed. This file is the overview and routing guide; concrete commands live in the functional skill directories."
version: 0.3.11
---

# webridge

> 手动入口：`/webridge`。客户端只发命令；bridge 在宿主机执行。

## 怎么用

`webridge` 是宿主机 bridge 与客户端命令入口。本文件只负责路由和共享约定，不写具体命令。

1. 按「技能地图」选一个功能目录，读它的 `SKILL.md`。
2. 命令清单见 [command-index.md](references/command-index.md)，参数见 [tools.yaml](references/tools.yaml)。
3. 运行前检查、异步、安全、错误等共享规则见 `references/`。

客户端只需要 `webridge` 和 bridge 地址；项目路径必须是宿主机路径。

## 技能地图

按当前主目标选一个目录；多目标时先解决阻塞项，再移交。

| 目录 | 负责 | 什么时候用 |
|------|------|------------|
| [initializer/](initializer/SKILL.md) | 状态、登录、项目窗口、退出、AppID、运行时 | 连接、登录、开窗、退出 |
| [project-manager/](project-manager/SKILL.md) | 项目列表、代码片段、[创建项目](project-manager/references/create-project-guide.md) | 导入/移除项目、分享/导入片段、新建项目 |
| [project-config/](project-config/SKILL.md) | 本地 `project.config.json` / private 配置 | 改域名校验、热重载、编译开关、AppID、基础库 |
| [compiler/](compiler/SKILL.md) | 编译、刷新模拟器、构建 npm | 编译到某页、刷新、校验 WXML/WXSS |
| [previewer/](previewer/SKILL.md) | 预览、二维码、上传 | 手机预览、扫码、发体验版 |
| [automator/](automator/SKILL.md) | 自动化端口、页面/画布自动化 | 点击、输入、滚动、断言、脚本 |
| [debugger/](debugger/SKILL.md) | 运行时诊断与取证 | console/network、截图、wx API、清缓存 |
| [cloudbase-operator/](cloudbase-operator/SKILL.md) | 云开发资源 | 云环境、云函数、数据库、存储、消息推送 |

- 按主目标进一个 skill，不跨 skill 混用命令。
- 只改配置走 `project-config`；预览/上传不必先开窗。
- 地图组件与腾讯位置服务 API 由外部 skill 处理，见 [map-skill-index.md](references/map-skill-index.md)。

## 共享约定

### 运行前门禁

- 每个会话首次进入需要开发者工具的 skill 前，做一次可用状态检查；`project-config` 跳过。
- 工具不可用、命令入口不存在或 `mustEnterInstaller: true` 时，停止业务并让用户在宿主机安装/更新；本包不提供安装流程。
- 版本关系、登录态、CLI 令牌见 [environment-readiness.md](references/environment-readiness.md)。

### 异步任务

- `pending + taskId` 不代表成功；只有 `login` / `auth` 主动轮询。
- 其他写操作提醒用户在开发者工具内确认，并保留 `pendingTask`；重发前先查旧任务。
- 完整规则见 [async-task-polling.md](references/async-task-polling.md)。

### 安全与失败

- 只调用已注册命令；上传、删除、云写、部署需用户确认；不绕过扫码等交互。
- 失败原样抛出；项目路径、配置或 AppID 错误按 [project-tool-error-guide.md](references/project-tool-error-guide.md) 后置处理。
- 安全边界见 [approval-policy.md](references/approval-policy.md)。

### 跨技能移交

带上 `nextSkill`、`project`、`confirmed`、`blocker`、`pendingTask`：目标目录、宿主机项目路径、已确认事实、未决项、未完成异步任务。

下一个 skill 不要重复可用状态检查，也不要无故重开项目窗口。

## 边界

- bridge 无鉴权；只在可信网络使用，或在前置代理加认证。
- `webridge` 只转发，不替调用方决定项目、端口、登录状态或云环境。
- `project-config` 的文件编辑不是转发命令；客户端看不到宿主机路径时，交给能访问项目文件的一方。
- 本包不安装/更新开发者工具；MCP 端口用于命令转发，自动化端口用于 automator 的 WebSocket。

## 参考

`references/` 包含：命令索引、参数注册表、运行前检查、异步任务、安全边界、项目错误处理、地图外部技能。
