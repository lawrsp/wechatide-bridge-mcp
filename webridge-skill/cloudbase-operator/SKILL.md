---
name: cloudbase-operator
description: >-
  小程序/小游戏云开发操作：云环境、云函数部署、云数据库、云存储、消息推送。
  用户提到云环境、云函数、集合/文档、云存储上传下载、消息推送/客服回调时使用。
  不负责项目窗口、编译、预览上传等本地开发者工具操作。
---

# cloudbase-operator

## 用途

云资源查询与变更。所有云命令统一走 `webridge` 命令面，不区分底层实现。

`env` 不明确时先 `cloud_env_list`，**禁止自动选环境**。

## 通用约束

- 云数据库、云存储、消息推送的写命令必须显式传 `appid` + `env`（`cloud_query_msg_push` 的 `listSupportedEvents` 可省略 env）。
- `env` 只能来自用户明确提供、上游已确认上下文，或 `cloud_env_list` 返回的环境 ID；禁止猜测。
- 写操作需用户确认；用户拒绝或超时后不要重试破坏性操作。
- 临时下载链接仅用于当前任务，不要写入代码或长期文档。

## 参数来源与调用顺序

1. **确定 `appid`**：使用用户提供或上游已确认的 AppID；只有本地项目路径时，可用 `cloud_env_list --project <project>` 从项目配置解析。
2. **确定 `env`**：已有用户确认的环境 ID 时复用；否则先 `cloud_env_list`，多环境时让用户选择。
3. 将选定的环境 ID 作为后续云函数、云数据库、云存储、消息推送命令的 `env`。
4. 再执行目标操作。

目标名称或路径不明确时，先读后写：

- 云函数：`cloud_fn_list` → `cloud_fn_info` / 部署。
- 云数据库：`cloud_db_read_struct` → `cloud_db_read_doc` / 写结构 / 写文档。
- 云存储：`cloud_query_storage` 的 `list` / `info` → `cloud_manage_storage`。
- 消息推送：`cloud_query_msg_push` → `cloud_manage_msg_push`（详见 [消息推送与客服自动回复](references/message-push-customer-service.md)）。

## 命令

| 意图 | 命令 | 必填参数 | 说明 |
|------|------|----------|------|
| 列环境 | `cloud_env_list` | 无（`appid` 或 `project` 至少一个） | 优先 `appid`；本地工程已有时也可用 `project` |
| 列云函数 | `cloud_fn_list` | `env` | 只读 |
| 查云函数 | `cloud_fn_info` | `env`、`names` | 只读；`names` 为函数名列表 |
| 完整部署云函数 | `cloud_fn_deploy` | `appid`、`env`、`path` | 写操作；目录名即函数名 |
| 增量部署云函数 | `cloud_fn_inc_deploy` | `appid`、`env`、`path`、`file` | 写操作；`file` 相对函数目录 |
| 读库结构 | `cloud_db_read_struct` | `appid`、`env`、`action` | 只读 |
| 写库结构 | `cloud_db_write_struct` | `appid`、`env`、`action`、`collectionName` | 写操作 |
| 读文档 | `cloud_db_read_doc` | `appid`、`env`、`collectionName` | 只读 |
| 写文档 | `cloud_db_write_doc` | `appid`、`env`、`action`、`collectionName` | 写操作 |
| 读存储 | `cloud_query_storage` | `appid`、`env`、`action`、`cloudPath` | `action`：`list` / `info` / `url` / `read` |
| 写存储 | `cloud_manage_storage` | `appid`、`env`、`action`、`cloudPath` | `action`：`upload` / `download` / `delete`；上传/删除需确认 |
| 查询消息推送 | `cloud_query_msg_push` | `appid`、`action` | `env` 在 `listSupportedEvents` 时可省略 |
| 管理消息推送 | `cloud_manage_msg_push` | `appid`、`env`、`function_name`、`action` | `action`：`subscribe` / `unsubscribe` / `setEnable` / `ensureCloudFunctionMode` / `ensureContainerMode` / `setContainerCallback`；写操作需确认 |

精确参数见 [references/tools.yaml](../references/tools.yaml) 或 `--help`。表里没列出的可选参数不要臆造。

## 示例

```bash
webridge cloud_env_list --appid <appid> --client <clientName>

webridge cloud_fn_deploy --appid <appid> --env <envId> --path <cloudFunctionDir> --remote-npm-install --client <clientName>
webridge cloud_fn_inc_deploy --appid <appid> --env <envId> --path <cloudFunctionDir> --file index.js --client <clientName>

webridge cloud_db_read_doc --appid <appid> --env <envId> --collection-name <collection> --query-file ./query.json --client <clientName>

webridge cloud_query_storage --appid <appid> --env <envId> --action list --cloud-path <cloudPath> --client <clientName>

webridge cloud_query_msg_push --appid <appid> --env <envId> --action list --client <clientName>
webridge cloud_manage_msg_push --appid <appid> --env <envId> --function-name <fnName> --action subscribe --client <clientName>
```

复杂 JSON 参数用 `--*-file`。更新文档优先 `$set` / `$inc` / `$unset`。

## 边界

- 云函数部署固定 `appid + path`；目录名即函数名。
- `cloud_query_storage` 的 `url` 与 upload 返回的临时链接不是永久 URL；不要依赖返回里的 `publicUrl` / `note`。
- 删除存储目录须明确 `cloudPath` 范围并传 `--is-directory`。
- 消息推送：同一 (MsgType, Event) 只能绑一个云函数；事件名以 `listSupportedEvents` 为准。
- 部分成功时保留真实返回结构，说明已成功和失败项。
- 云环境 ID 不明确时禁止自动挑选；先让用户选。

## 失败快表

| 情况 | 处理 |
|------|------|
| env 不明 / 多环境 | `cloud_env_list` 后让用户选；**禁止**自动挑 |
| 环境未开通 / 无权限 | 说明需要在公众平台开通或换有权限账号；不要死循环部署 |
| 用户拒绝或确认超时 | **不要**重试写操作 |
| 项目路径/配置/AppID 错误 | 按 [项目错误后置处理](../references/project-tool-error-guide.md) |
| 部署或写库部分成功 | 原样保留返回结构，说明已成功与失败项 |
| 消息推送 version 冲突 | 先 `cloud_query_msg_push --action list`，再重试 manage |
| 消息推送/客服细节 | 读 [消息推送与客服自动回复](references/message-push-customer-service.md) |

## 移交

遵循根 SKILL 的「跨技能移交」。

| 目标 | 还需 |
|------|------|
| project-config | 需要改 `cloudfunctionRoot` 等本地配置时 |
| debugger | 云调用失败且要对照小程序侧日志时：`project` + 现象 |
| previewer | 需要上传体验版以便真机验证时：`project` |
| 结束 | AppID、env、已做读写操作摘要 |

## 备注

小程序/小游戏侧 FileId 形如 `cloud://<envid>.<bucketid>/xxx/`。
