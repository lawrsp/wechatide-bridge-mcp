---
name: compiler
description: >-
  小程序/小游戏编译与模拟器刷新：打开指定页面、编译 WXML/WXSS、构建 npm、刷新模拟器。
  小游戏以刷新模拟器与构建 npm 为主；单文件 WXML/WXSS 编译仅小程序页面适用。
  用户说编译一下、跳到某页看效果、构建 npm、模拟器没刷新时使用。
---

# compiler

## 用途

区分两种目标：

- **让模拟器跑起来看效果**：打开指定页面或刷新模拟器。
- **校验局部文件编译产物**：读取 WXML/WXSS 的编译结果摘要。

本 skill 使用统一命令面；不需要在客户端区分底层实现。窗口未开时先走 `initializer`。

## 命令

| 意图 | 命令 | 说明 |
|------|------|------|
| 编译并打开指定页面 | `simulator_open_page` | 触发项目窗口模拟器编译，跳到目标页 |
| 刷新模拟器 / 等同工具栏编译 | `simulator_refresh` | 成功只表示已触发，不等于编译通过 |
| 校验 WXML（仅小程序） | `compile_wxml` | 只读获取模板编译结果摘要 |
| 校验 WXSS（仅小程序） | `compile_wxss` | 只读获取样式编译结果摘要 |
| 构建 npm | `build_npm` | 会改本地产物；本 skill 为主归属 |

精确参数见 [references/tools.yaml](../references/tools.yaml) 或 `--help`。

## 示例

```bash
webridge simulator_open_page --project "C:\work\app" --page pages/index/index --query id=1 --client <clientName>
webridge simulator_refresh --project "C:\work\app" --client <clientName>
webridge build_npm --project "C:\work\app" --compile-type miniprogram --client <clientName>
webridge compile_wxml --project "C:\work\app" --file-path pages/index/index.wxml --client <clientName>
webridge compile_wxss --project "C:\work\app" --file-path pages/index/index.wxss --client <clientName>
```

需要开窗时先走 `initializer`。`build_npm` 的 `--compile-type` 枚举以 `tools.yaml` 为准（当前为 `miniprogram` / `plugin`）；小游戏构建 npm 时不要传 `game`，使用默认值或按工具实际返回处理。

## 边界

- `simulator_open_page` / `simulator_refresh` 成功 ≠ 整包或单文件编译通过。
- `compile_wxml` / `compile_wxss` 只覆盖局部，不代表整包构建成功；且仅适用于小程序页面模板和样式，不要用于小游戏工程。
- 小游戏以 `simulator_refresh` 和 `build_npm` 为主。
- `build_npm` 会改本地产物，排查问题时不要默认执行。

## 失败快表

| 情况 | 处理 |
|------|------|
| 窗口未开 / 开窗类错误 | 先经 `initializer` 打开项目窗口；项目错误按 [项目错误后置处理](../references/project-tool-error-guide.md) |
| `simulator_refresh` 成功但仍异常 | 用 `debugger` 取 console/截图；不要连续无差别刷新 |
| 对小游戏调用 `compile_wxml` / `compile_wxss` | 停止，改用 `simulator_refresh` / `build_npm` |
| `build_npm` 失败 | 原样报告依赖或产物错误；未要求时不要反复构建 |
| 编译结果与预期不符 | 先确认当前页和项目路径，再移交 `debugger` |

## 移交

| 目标 | 还需 |
|------|------|
| automator | 已打开的页面路径、待验证点 |
| debugger | 编译后现象、目标页、是否已刷新 |
| previewer | `project`；可不经模拟器直接预览 |
