---
name: project-config
description: >-
  通过读写项目根目录 project.config.json / project.private.config.json 管理
  小程序/小游戏项目配置（合法域名校验、热重载、ES6/增强编译、上传压缩、
  miniprogramRoot、appid、基础库、compileType 等）。不调用 webridge 命令。
  用户提到 project.config、项目设置、关域名校验时使用。
---

# project-config

## 用途

直接编辑项目配置文件，管理本地和编译设置。本 skill **不调用**开发者工具命令，也不要求工具在线、登录或打开窗口。

这些文件必须在项目所在环境读写。如果 agent 只能访问客户端文件系统、看不到宿主机项目目录，需要用户协助或通过共享挂载完成；不要假设宿主机路径在客户端可见，也不要假装已写入。

只有后续移交到需要开发者工具的 skill 时，才执行根 SKILL 的可用状态门禁。

字段与写入规则以本 skill 及 [字段速查](references/project-config-fields.md) 为准；官方文档仅作补充：[项目配置文件](https://developers.weixin.qq.com/miniprogram/dev/devtools/projectconfig.html)。

## 文件与生效规则

| 文件 | 作用 |
|------|------|
| `project.config.json` | 团队共享；影响编译/上传产物的开关必须写这里 |
| `project.private.config.json` | 个人本机偏好；同名字段优先级更高 |

1. private 覆盖 common 的同名字段。
2. 开发期偏好 → 优先改 private 的 `setting`。
3. 编译/上传产物开关 → 只能改 common 的 `setting`。
4. 配置不生效时，先查 private 是否覆盖。
5. `packOptions` / `watchOptions` 等改动后，可能需要重开项目。

## 工作流

1. 读 common（必要时读 private）。
2. 按覆盖规则确定实际生效值。
3. 选择正确的写入文件。
4. **合并修改**：保留其余字段，保证合法 JSON。
5. 说明改了哪个文件、哪些字段，以及是否需要重开项目。

## 常见意图

| 意图 | 文件 | 修改 |
|------|------|------|
| 关合法域名校验 | private | `setting.urlCheck` → `false` |
| 开热重载 | private | `setting.compileHotReLoad` → `true` |
| 开 Skyline 调试 | private | `setting.skylineRenderEnable` → `true` |
| 开 ES6 + 增强编译 | common | `setting.es6` 与 `enhance` **同开同关** |
| 上传压缩 JS/WXSS/WXML | common | `minified` / `minifyWXSS` / `minifyWXML` |
| 改源码目录 / 基础库 / AppID | common（AppID 若 private 已有则以 private 为准） | `miniprogramRoot` / `libVersion` / `appid` |
| 配置云函数目录 | common | `cloudfunctionRoot` |

完整字段表：[references/project-config-fields.md](references/project-config-fields.md)。

## 约定

- 不为此调用 `webridge` 命令。
- 不为此检查或启动开发者工具，不要求登录。
- 优先使用本 skill 和字段速查中出现的字段；不要编造未出现过的字段名。
- 不适合：开/关窗口、预览、上传、自动化；也不改开发者工具的全局偏好。

## 失败快表

| 情况 | 处理 |
|------|------|
| JSON 解析失败 | 修掉注释、尾逗号、截断或编码问题，保证标准 JSON 可解析 |
| 改了 common 不生效 | 检查 private 是否有同名字段覆盖 |
| 改完模拟器无变化 | 可能需要重开项目；移交 `initializer` 重新开窗 |
| 带项目路径的命令报配置错误 | 按 [项目错误后置处理](../references/project-tool-error-guide.md) 处理 |

## 移交

改完配置后按根 SKILL 移交，至少带上 `project` 和已改文件/字段。

| 目标 | 还需 |
|------|------|
| initializer | 需要模拟器生效时；可能需重开窗口 |
| previewer | 预览/上传；通常不需要开窗 |
| project-manager | 需要把项目加入列表，或从零创建项目 |
| 结束 | 已改文件、字段和是否需要重开项目 |
