---
name: wechatide-bridge
description: "Use when a client (Docker/WSL container or another machine on the LAN) needs to run WeChat DevTools commands on a host where the DevTools CLIs are installed. Wechatide-bridge is the MCP server that forwards calls to two independent CLIs on that host: `cli` (native WeChat DevTools CLI) and `wechatide` (wechatide CLI). Use this skill first; it routes to the cli and wechatide reference docs."
disable-model-invocation: true
---

# wechatide-bridge

> 手动入口：`/wechatide-bridge`。这是唯一入口；按工作类型读 `cli/SKILL.md` 或 `wechatide/SKILL.md`。

## 这是什么

`wechatide-bridge` 是运行在宿主机上的 MCP 服务。客户机（Docker/WSL 容器、局域网主机等使用此SKILL的机器）通过它把命令转发到宿主机上：

| 能力                   | MCP 工具    | 底层命令                    | 对应文档             |
|------------------------|-------------|-----------------------------|----------------------|
| 微信开发者工具原生 CLI | `cli`       | `cli` / `cli.bat`           | `cli/SKILL.md`       |
| wechatide CLI          | `wechatide` | `wechatide` /`wechatid.cmd` | `wechatide/SKILL.md` |

两个工具都是“一次调用 → 在宿主机执行一次命令 → 返回退出码和输出”。

## 先去哪里

- 跑 `miniprogram-automator`、打开/重开自动化端口、`open/close/login/preview/upload/quit` 等原生 CLI 操作 → 读 `cli/SKILL.md`。
- 项目窗口、编译、预览上传、调试取证、云开发、`automation_*` 等 `wechatide` 工具 → 读 `wechatide/SKILL.md`。
- 只想确认 bridge 是否活着 → `GET http://<bridge-host>:8787/healthz`。

## 调用方式

MCP 地址：`http://<bridge-host>:8787/mcp`（Streamable HTTP）。

两个工具的参数都是“子命令 + 原始参数”：

```json
{"name": "cli", "arguments": {"tool": "auto", "args": ["--project", "C:\\work\\app"]}}
```

```json
{"name": "wechatide", "arguments": {"tool": "check_wechatide_status", "args": ["--skill-version", "0.3.11"]}}
```

`wechatide` 还可传 `client`（默认取 bridge 的 `-wechatide-client`）、`token`、`timeoutSeconds`。

## 技能与资源

- 本目录是一个技能：`skills/SKILL.md`（本文件，唯一入口）、`skills/cli/SKILL.md`（原生 CLI 参考）、`skills/wechatide/`（wechatide 参考，25 个文件）。
- 通过 MCP 也可以读取三组内容（这些是资源工具，不产生额外技能入口）：
  - `cli_skill` / `cli://skill/<path>`
  - `wechatide_skill` / `wechatide://skill/<path>`
  - `wechatide_bridge_skill` / `wechatide-bridge://skill/<path>`

## 边界

- bridge 本身没有鉴权；能访问 8787 的客户端可以在宿主机执行这两个 CLI 的已支持命令。
- bridge 只负责转发 CLI 调用，不替调用方决定项目、端口或登录状态。
- `wechatide` 参考里的 installer node 脚本、`project-config` 本地文件编辑不是 CLI 调用，不在 bridge 转发范围；这些步骤需要在宿主机执行或由用户完成。
- 自动化端口与 bridge 端口是两个端口：8787 用于 MCP，9420（或 `--auto-port`）用于 automator 的 WebSocket。
