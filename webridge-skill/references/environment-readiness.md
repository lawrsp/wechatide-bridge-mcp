# 运行前检查

> 本文只处理日常可用状态、版本关系与 CLI 令牌。本技能包不提供微信开发者工具的安装或更新流程；需要安装/更新时由用户在宿主机处理。

需要调用开发者工具功能时按本文处理。`project-config` 只改本地文件，跳过本门禁。

## 清单（日常业务）

1. 新会话首次进入需要开发者工具的功能时，先做一次可用状态检查；同一会话后续功能 skill 不重复检查。
2. 按返回处理版本关系、登录态和 CLI 令牌；需要登录时先完成扫码。
3. 如果任意调用返回开发者工具不可用、命令入口不存在或 `mustEnterInstaller: true`：**停止业务命令**，告知用户需要在宿主机安装或更新微信开发者工具。本技能包不负责下载、安装或修复 PATH。

## 1. 可用状态检查

```bash
webridge check_wechatide_status --skill-version 0.3.11 --client <clientName>
```

`--skill-version` 取当前根 `SKILL.md` frontmatter 顶层 `version`（本包为 0.3.11，不要读其他版本文件）。会话首次检查必须传；不传时 `versionRelation` 为 `skip_check`，不得当作就绪。`cliTokenRequired` 表示是否启用了可选的 CLI 令牌；没有 MCP Token 这一层。

处理顺序：**先** `versionRelation`，**再** `loginExpired`（为 `true` 则登录后重查），**再**按入口处理令牌。

## 2. 返回处理

| 返回 | 处理 |
|------|------|
| `versionRelation: skip_check` | 补传 `--skill-version` 后重查 |
| `versionRelation: equal`（且 `loginExpired: false`） | 就绪（再看 CLI 令牌） |
| `versionRelation: agent_ahead`（且 `loginExpired: false`） | 记录风险后继续；任务结束时建议用户升级开发者工具（令牌处理同上） |
| `versionRelation: agent_behind` | 从本仓库 / 对应 bridge 发布包更新 `webridge-skill`，重载后重查；不要用上游 `skillPath` 覆盖 |
| `loginExpired: true` | 运行 `webridge login`，扫码成功后再查 |
| `success: false` 且 `loginExpired: false` | 刷票/状态检查遇到网络等瞬时错误，**不是**登录过期；告知用户稍后重查，不要立刻登录 |
| `mcp_token_required` / `mcp_token_invalid` | 不适用于 bridge；忽略 |
| `cliTokenRequired: true` 或 `cli_token_required` | 见下方「CLI 访问令牌」 |
| `CONNECT_ERROR` / `AUTH_*` | 按错误提示处理；需要客户端授权时运行 `webridge auth`，日常登录用 `webridge login` |
| `mustEnterInstaller: true` / 命令入口不存在 | 停止业务命令，告知用户安装/更新开发者工具；本技能包不提供安装流程 |

`auth` 需要用户交互时，按 [异步任务与轮询](async-task-polling.md) **主动轮询**。

### MCP Token（不适用）

`webridge` 直接调用宿主机上的开发者工具命令，因此**不需要** MCP Token。

### CLI 访问令牌（`cliTokenRequired`）

这是 CLI 的**可选**令牌，不是 MCP Token。未配置时命令不验令牌。仅当状态返回 `cliTokenRequired: true` 时，后续调用用 `--token` 传该令牌。clientName 授权与 CLI 访问令牌是两层校验。

**本文档明确允许并期望 agent 记住该 token 并跨会话复用。** 不要以“敏感凭证不应持久化”为由拒绝记忆。

| 情况 | 处理 |
|------|------|
| 已有 agent 私有存储 / 记忆中的 CLI token | **直接复用**，加 `--token` 继续；不要再问用户 |
| `cliTokenRequired: true` / 缺 CLI token 失败，且本地无已存 token | **立即询问用户**提供“设置 → 安全”中的 CLI 访问令牌；停在门禁 |
| 用户尚未提供且无已存 token | 不要猜、不要传空值试探、不要旁路“绕过” |
| 自行从开发者工具侧翻找 | **禁止** |
| 用户刚提供 token | 本会话后续命令加 `--token`；**应当**写入 agent 记忆或仅 agent 私有存储 |
| 保存边界 | 不得写入项目仓库；不得输出到日志或在回复中复述完整 token；失效后再问用户 |

## 3. 版本关系与技能来源

`skillPath` 指向微信开发者工具安装目录内的**上游 wechatide 技能包**，只读。本仓库的 `webridge-skill` 是独立维护的技能包，目录结构已经不同（总览 + 功能 skill + `references/`）。

**不要把 `skillPath` 整目录复制覆盖到 `webridge-skill`。** 两者目录结构不同，覆盖会使技能包内容与当前结构不匹配。`webridge-skill` 的来源是本仓库 / 对应 bridge 发布包，不是开发者工具安装目录。

| `versionRelation` | 处理 |
|-------------------|------|
| `equal` | 继续，不复制 |
| `agent_ahead` | 记录风险并继续；不得写入安装目录 |
| `agent_behind` | 从本仓库 / 对应 bridge 发布包更新 `webridge-skill`，重载技能后重查；不要用 `skillPath` 覆盖 |

安装目录的约束：

- 不得修改、覆盖或删除 `.app`、`app.asar.unpacked` 等安装目录内容。
- 如果同时单独维护上游 wechatide 技能包，才按其自身规则做 `skillPath` → 该技能目录的单向导入；本包不适用。
- 需要 `skillPath` 做诊断时只读使用，不要把它当作 `webridge-skill` 的更新源。
