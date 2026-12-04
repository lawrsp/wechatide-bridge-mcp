---
name: project-manager
description: >-
  管理微信开发者工具项目列表与代码片段：查询、导入、分享、从列表移除，以及从零创建项目。
  不打开项目窗口。用户说项目列表、导入项目、分享或导入代码片段、从列表移除、新建项目时使用。
---

# project-manager

## 用途

管理开发者工具里的「项目列表」和代码片段，不替代 `initializer` 的开窗流程。本 skill 只处理列表与登记，不负责打开模拟器、编译、预览或调试。

从零创建项目目录、配置并导入列表：读 [创建项目指南](references/create-project-guide.md)。配置字段写作规则走 `project-config`，导入动作使用本 skill 的命令。

## 命令

| 意图 | 命令 | 说明 |
|------|------|------|
| 列出已导入项目 | `project_list` | 只读；默认看主列表，可切换范围 |
| 导入本地项目到列表 | `project_import` | 不打开窗口；已在列表时返回已导入状态 |
| 从列表移除项目 | `project_remove` | 只删列表项，不删磁盘；窗口开着会一并关闭 |
| 分享为代码片段 | `share_minicode` | 返回分享链接，不打开窗口 |
| 导入代码片段 | `import_minicode` | 下载、解包并登记项目，不打开不执行 |

精确参数见 [references/tools.yaml](../references/tools.yaml) 或 `--help`；完整命令索引见 [references/command-index.md](../references/command-index.md)。

## 示例

```bash
webridge project_list --client <clientName>
webridge project_list --scope all --client <clientName>

webridge project_import --project "C:\work\app" --client <clientName>

webridge share_minicode --project "C:\work\app" --client <clientName>
webridge import_minicode --link "<minicodeLink>" --client <clientName>

webridge project_remove --project "C:\work\app" --client <clientName>
```

## 工作流

1. 需要看现状时先 `project_list`；默认范围不包含所有项目类型时可显式切换。
2. 把已有本地目录加入列表：`project_import`。
3. 从零创建：按 [创建项目指南](references/create-project-guide.md) 准备目录和配置，再 `project_import`。
4. 分享代码片段：`share_minicode`。
5. 导入代码片段：`import_minicode`；返回项目路径后，**先检查**项目配置、依赖脚本、可执行代码、网络请求和文件操作，再交给 `initializer` 开窗。
6. 从列表移除：`project_remove`，需用户确认；它不会删除磁盘文件。
7. 需要编译或调试：移交 `initializer` 打开项目窗口。

## 与开窗命令的区别

| 命令 | 作用 |
|------|------|
| `project_import` | 校验路径/配置/AppID 后加入项目列表，不开窗 |
| `open_project_window`（initializer） | 打开模拟器窗口 |
| `close_project_window`（initializer） | 关闭窗口，列表项仍在 |

`import_minicode` 只下载、解包并登记，不会打开或执行代码；安全检查通过前不得开窗运行。

## 边界

- 不打开项目窗口，不编译，不预览，不上传。
- 未登录时先按 `initializer` 完成登录与环境检查。
- `project_remove` 只影响列表；不要在用户未确认时执行。
- 代码片段导入后必须先做安全检查，再运行。

## 失败快表

| 情况 | 处理 |
|------|------|
| 项目路径、配置或 AppID 错误（import） | 按 [项目错误后置处理](../references/project-tool-error-guide.md) 修复后重试 |
| 分享时登录态失效 | 先完成登录，再重试分享 |
| `import_minicode` 返回项目路径 | 先安全检查代码，再交给 `initializer` 开窗 |
| `project_remove` 进入待确认或用户取消 | 不要自动再删；按 [异步任务与轮询](../references/async-task-polling.md) 处理 |
| 列表为空 | 说明尚未导入；从零创建走创建项目指南 |

## 移交

遵循根 SKILL 的「跨技能移交」。

| 目标 | 还需带上 |
|------|----------|
| initializer | `project`；说明需要开窗 |
| previewer | `project`；预览/上传可不打开窗口 |
| project-manager 的创建指南 | 用户要从零建目录时 |
| 结束 | 列表或代码片段变更摘要（已导入 / 已分享 / 已移除） |
