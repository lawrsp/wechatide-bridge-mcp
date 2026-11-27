---
name: wechatide-automator
description: "Use when running, debugging, or repairing WeChat Mini Program automator (miniprogram-automator) tests from WSL/Docker against WeChat DevTools on a Windows host through wechatide-bridge-mcp; covers opening the automation port, connecting to the returned wsEndpoint, and reopening it after the automator closes the automation service."
disable-model-invocation: true
---

# 微信小程序 automator 测试（通过 wechatide-bridge-mcp）

## 何时使用

- 在 WSL / Docker 里跑 `miniprogram-automator`，而微信开发者工具运行在 Windows 主机上。
- 测试报连接失败、`ECONNREFUSED`、超时，或测试中途自动化服务被关闭。
- 不确定自动化端口当前是否已开启。

不适用：bridge 本身没有运行；或者你在 Windows 上可以直接调用 `cli.bat`。

## 前提

- bridge 运行在 **Windows 主机**，MCP 地址为 `http://host.docker.internal:8787/mcp`（Streamable HTTP）。
- 连通性检查：

  ```bash
  curl http://host.docker.internal:8787/healthz
  # {"autoPort":9420,"automationOpen":false,"ok":true}
  ```

- 项目路径必须是 **Windows 可见路径**（如 `C:\work\app`），不能是 Docker 内路径。
- `project` 每次调用都要传，不存在默认项目。

MCP 客户端配置示例：

```json
{
  "mcpServers": {
    "wechatide": {
      "type": "http",
      "url": "http://host.docker.internal:8787/mcp"
    }
  }
}
```

## 标准流程

1. （可选）调用 `automation_status`，确认端口是否已经打开。
2. 调用 `open_automation`，参数：

   ```json
   {"project": "C:\\work\\app"}
   ```

   返回中的 `wsEndpoint` 就是 automator 要连的地址，例如
   `ws://host.docker.internal:9420`。首次启动可能需要数秒到数十秒；工具默认最多等 120 秒。
3. 用返回的 `wsEndpoint` 连接：

   ```js
   const automator = require('miniprogram-automator')
   const miniProgram = await automator.connect({ wsEndpoint })
   ```

4. 执行测试。
5. 如果连接断开、`automation_status` 显示 `open:false`，或测试代码关闭了自动化服务：
   再次调用 `open_automation`（同一个 `project`），然后重新 `connect`。
6. 结束时按需调用 `miniProgram.close()`；bridge 不提供关闭端口的工具。

## 工具语义

### automation_status

无参数。返回：

```json
{"open": true, "port": 9420, "wsEndpoint": "ws://host.docker.internal:9420", "project": "C:/work/app"}
```

`project` 为空表示端口是在 bridge 之外打开的（例如 bridge 重启过），bridge 不知道它属于哪个项目。

### open_automation

参数：

- `project`（必填）：Windows 绝对路径。

返回 `{open, port, wsEndpoint, project, alreadyOpen?, launched?, elapsedMs?}`。
**幂等**：端口已为同一项目打开时直接返回 `alreadyOpen: true`，不会重复启动 CLI。

报错场景：项目路径不存在、CLI 未登录/执行失败、等待超时、端口已为**另一个**项目打开。

## 规则

- 一个开发者工具实例同一时间只自动化一个项目。端口已为 A 打开时请求 B 会报错；先关闭 A（`miniProgram.close()` 或关闭开发者工具窗口），再打开 B。
- 不要从 Docker 里直接调用 `cli.bat`，那是 bridge 的职责。
- 不要用 `127.0.0.1` 替换 `wsEndpoint` 的主机名：在 Docker 容器里它指向容器自身。
- `alreadyOpen` 且 `project` 为空时，bridge 无法验证端口属于谁；连接后先做一次 `miniProgram.currentPage()` 或项目特有断言，确认不是错的项目。
- 工具错误会附带截断后的 CLI 输出，先读它再重试；不要对同一错误盲目循环调用。
- 单个 bridge 不支持多项目并发。真要并行，需要多个开发者工具实例（独立安装副本 + 独立 `--user-data-dir` + 各自端口）和多个 bridge 实例。

## 其他开发者工具操作（wechatide）

非自动化操作（开窗、登录、预览/上传、编译、调试、云开发）用 `wechatide` 工具转发到 Windows 宿主：

```json
{"client": "<与授权弹窗一致>", "tool": "open_project_window", "args": ["--project", "C:\\work\\app"]}
```

工具名和参数见内置技能组：调用 `wechatide_skill` 不传 path 得到 25 个文件的清单，传 `references/tool-index.md` 或 `skills/automator/SKILL.md` 等读取原文；也可以直接读 `wechatide://skill/<path>` 资源。技能组与上游 `wechatide-skill` 一一对应，其中的路径参数同样必须是 Windows 路径。

`wechatide` 返回 `exitCode`/`stdout`/`stderr`；非零退出会把调用标记为工具错误，但输出仍完整返回，先读输出再决定是否重试。

## 排障

| 现象 | 处理 |
| --- | --- |
| `connect ECONNREFUSED` / 连接超时 | 端口没开或已关闭：调用 `open_automation`；确认 Windows 防火墙放行 9420 |
| 连不上 8787 | bridge 是否在 Windows 上以 `-listen 0.0.0.0:8787` 运行；容器能否解析 `host.docker.internal`（原生 Docker 需 `--add-host=host.docker.internal:host-gateway`） |
| `project path ... not accessible` | 传 Windows 路径，不要传 Docker 路径 |
| CLI 失败 / 提示登录 | 在开发者工具里登录，并在「设置 → 安全设置」开启服务端口和 CLI/HTTP 调用 |
| `already open for project ...` | 端口已被另一个项目占用：先关闭那个项目的自动化，或改用另一个 IDE 实例 |
| `simulator launch failed` | 同一 IDE 实例有多个项目在抢自动化资源：只保留一个项目，或改用多实例 |
