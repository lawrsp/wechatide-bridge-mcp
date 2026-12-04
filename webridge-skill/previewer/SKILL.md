---
name: previewer
description: >-
  小程序/小游戏预览与发布：自动推送手机预览、生成预览二维码、上传体验版。
  用户说预览、发到手机、扫码预览、上传代码、发布体验版时使用。不负责编译、调试或云操作。
---

# previewer

## 用途

预览与上传。默认预览命令是 `auto_preview`。**预览通常不需要先打开项目窗口。**

本 skill 使用统一命令面；预览、二维码、上传都归在这里，不区分底层实现。

## 命令

| 意图 | 命令 | 说明 |
|------|------|------|
| 预览 / 发到手机 / 真机预览 / 自动预览 | `auto_preview` | 必填 `project`；可指定页面、query、scene |
| 同步生成预览二维码 | `sync_preview` | 返回 CLI 输出；可使用原生 CLI 的二维码参数 |
| 要二维码 / 扫码预览 | `create_preview_qrcode` | 优先让二维码在窗口中展示 |
| 上传代码 / 发布体验版 | `upload` | **仅在用户明确要求时调用** |
| 同步上传体验版 | `sync_upload` | 返回 CLI 输出；版本参数是 `--version` |

精确参数见 [references/tools.yaml](../references/tools.yaml) 或 `--help`。

## 示例

```bash
# 自动预览到手机
webridge auto_preview --project "C:\work\app" --client <clientName>

# 指定页面预览
webridge auto_preview --project "C:\work\app" --page-path pages/index/index --query id=1 --client <clientName>

# 生成可扫码的预览二维码
webridge create_preview_qrcode --project "C:\work\app" --qr-format window --client <clientName>

# 上传体验版（用户明确要求后）
webridge upload --project "C:\work\app" --upload-version 1.0.0 --desc "build 42" --client <clientName>
```

`auto_preview` 不要传本地输出路径类参数；需要落地二维码或信息文件时用 `create_preview_qrcode`。

### sync_preview

同步生成预览二维码，等待原生 CLI 返回。

```bash
webridge sync_preview --project "C:\work\app"
webridge sync_preview --project "C:\work\app" --qr-format terminal
```

参数：`--project` 必填；`--qr-format` / `--qr-output` 按原生 CLI 支持情况传。返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated`；非零 `exitCode` 时 `webridge` 以同样退出码退出。

### sync_upload

同步上传体验版，等待原生 CLI 返回。

```bash
webridge sync_upload --project "C:\work\app" --version 1.0.0 --desc "build 42"
```

参数：`--project` 必填；`--version` 是上传版本号；`--desc` 是版本描述。返回 CLI 输出；非零 `exitCode` 时以同样退出码退出。

## 边界

- 只处理预览、二维码和上传。
- 预览不等于上传体验版；`upload` 仅在用户明确要求“上传代码”或“发布体验版”时调用。
- 上传前通常需要登录；提示未登录时先按 `initializer` 完成登录。
- 预览/上传不必先打开项目窗口；需要先看模拟器效果时走 `compiler`。

## 失败快表

| 情况 | 处理 |
|------|------|
| 项目路径、配置或 AppID 错误 | 按 [项目错误后置处理](../references/project-tool-error-guide.md) 修复后重试 |
| 提示未登录 | 先完成登录，再重试预览/上传 |
| 用户拒绝上传或确认取消 | **不要**自动再次上传 |
| 预览/上传权限或账号问题 | 说明需要开发者权限或重新登录；不要死循环重试 |
| 超时 | 原样报告；可询问用户是否重试一次，不要静默连续调用 |

## 移交

遵循根 SKILL 的「跨技能移交」。

| 目标 | 还需 |
|------|------|
| debugger | 预览失败现象、`project`、相关页面路径 |
| compiler | 需要先在模拟器验证时：说明要开窗和目标页 |
| initializer | 需要登录或开窗时：`project` 或登录态 |
| 结束 | 预览/上传结果摘要 |
