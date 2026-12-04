# 命令索引

本索引按功能 skill 分组。所有命令都属于同一套 `webridge` 命令面，不区分底层实现；新任务只使用这里的命令。

- 对命令名或用法不确定时，先运行 `webridge <command> --help`，再查阅 [tools.yaml](tools.yaml) 的完整参数与返回字段。
- `tools.yaml` 的 `scenes` **第一项为主归属**；多项时其余为可借用 skill。共享命令不要跨 skill 随意混用。
- 主归属表见文末「共享命令的主归属」。

## 调用约定

```text
webridge <command> [args...] [--client NAME] [--token TOKEN] [--timeout N]
```

| 选项 | 位置 | 说明 |
|------|------|------|
| `--server URL` | 命令前 | MCP 地址；默认 `http://127.0.0.1:8787/mcp`，也可用环境变量 `WEBRIDGE_SERVER` |
| `--client NAME` | 命令后任意位置 | 当前 agent 产品简称，须与授权弹窗一致；同一会话内保持不变 |
| `--token TOKEN` | 命令后任意位置 | CLI 访问令牌；仅宿主机启用时使用 |
| `--timeout N` | 命令后任意位置 | 超时秒数，1–600，默认 300 |
| `--` | 命令后 | 其后参数不再解析，全部透传给宿主命令 |

- 命令只有一个字段，后面全是参数；输出默认是 JSON。
- 少数命令（如 `automator`）不接受 `--client` / `--token`，以 `--help` 为准；`auth` 和 `automator` 的端口参数见对应功能 skill，不在 `tools.yaml`。
- 转发到宿主机的业务命令会返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated` 等字段；非零 `exitCode` 时 `webridge` 也以同样退出码退出。`skill` / `health` / `version` / `help` / `serve` 是客户端自身命令，输出各自格式。
- 项目路径、输出路径等参数都是宿主机路径；参数类型是 object/array 时可用 JSON 或 `--<field>-file` 指定一个宿主机上的文件。

## 客户端命令

| 命令 | 用途 |
|------|------|
| `serve` | 在宿主机启动 bridge 服务 |
| `skill` | 列出或读取当前客户端二进制内置的技能包（本地，不需要 bridge 在线）：`skill list` / `skill read <path>` |
| `health` | 检查 bridge 服务与自动化端口状态 |
| `version` | 打印 webridge 版本 |
| `help` | 查看命令帮助 |

## initializer

| 命令 | 摘要 |
|------|------|
| `check_wechatide_status` | 只读获取登录态（`loginExpired`）、当前用户（`loginUser`）、技能版本关系（`versionRelation`）、CLI 可选令牌（`cliTokenRequired`）；不触发登录 |
| `login` | 触发扫码登录并返回 `taskId`；可打开独立置顶窗口，或直接向 agent 返回二维码图片 |
| `sync_login` | 同步登录；无必填参数；返回 CLI 输出，不返回 `taskId` |
| `auth` | 客户端授权；需要用户交互时同样返回 `taskId`，属于必须主动轮询的会话命令 |
| `open_project_window` | 打开包含模拟器的项目窗口；窗口已存在时复用并返回窗口 ID |
| `sync_open` | 同步打开项目窗口；参数 `--project`；返回 CLI 输出，不返回窗口 ID |
| `close_project_window` | 关闭包含模拟器的项目窗口，不等于完全退出开发者工具 |
| `sync_close` | 同步关闭项目窗口；参数 `--project`；返回 CLI 输出 |
| `quit` | 关闭开发者工具 |
| `sync_quit` | 同步退出开发者工具；无必填参数；返回 CLI 输出 |
| `get_user_appids` | 获取当前登录用户可管理的全部 AppID，可按小程序/小游戏过滤 |
| `automation_runtime_info` | 读取当前小程序运行时信息（主归属 initializer；automator、debugger 可只读借用） |
| `polling_task_result` | 通用异步结果查询：任何需要用户授权、扫码或操作确认的任务都会返回 `taskId` |

## project-manager

| 命令 | 摘要 |
|------|------|
| `project_list` | 只读列出已导入的项目列表；默认主列表，可通过范围参数查看其他项目；不等于打开窗口 |
| `project_import` | 将本地项目目录导入项目列表，不打开窗口；路径已在列表中时返回已导入 |
| `project_remove` | 从项目列表移除项目，不删除磁盘文件，不等于关闭整个开发者工具 |
| `share_minicode` | 将本地项目分享为代码片段并返回链接，不打开窗口 |
| `import_minicode` | 通过代码片段链接导入项目并加入列表，不打开窗口；导入后须先检查代码安全性 |

从零创建项目的流程见 [创建项目指南](../project-manager/references/create-project-guide.md)。

## project-config

本 skill 不调用 `webridge` 命令；它直接读写 `project.config.json` / `project.private.config.json`。字段表见 [project-config-fields.md](../project-config/references/project-config-fields.md)。

## compiler

| 命令 | 摘要 |
|------|------|
| `simulator_open_page` | 触发项目窗口模拟器编译并打开指定页面 |
| `simulator_refresh` | 触发模拟器重新编译/刷新当前页面；不返回编译结果（主归属 compiler；debugger 可借用） |
| `compile_wxml` | 只读获取 WXML 模板编译结果摘要，仅小程序页面适用 |
| `compile_wxss` | 只读获取 WXSS 样式编译结果摘要，仅小程序页面适用 |
| `build_npm` | 构建 npm；会改本地产物 |

## previewer

| 命令 | 摘要 |
|------|------|
| `auto_preview` | 把预览直接推送到开发者微信，无需生成二维码文件 |
| `sync_preview` | 同步生成预览二维码；参数 `--project`；返回 CLI 输出 |
| `create_preview_qrcode` | 生成可扫码的预览二维码；默认在窗口中展示，无需指定本地输出路径 |
| `upload` | 上传代码包（发布体验版）；仅在用户明确要求时调用 |
| `sync_upload` | 同步上传体验版；参数 `--project`、`--version`、`--desc`；返回 CLI 输出 |

## automator

| 命令 | 摘要 |
|------|------|
| `automator` | 打开/复用自动化端口，等待端口可连接后返回 `wsEndpoint`，供 `miniprogram-automator` 连接 |
| `automation_navigate` | 在当前小程序运行时执行页面导航；不负责页面断言 |
| `automation_element_action` | 读取或操作页面元素；有 selector 时按元素操作，`tap`/`touch*`/`longpress` 也可传 `x`/`y` 坐标 |
| `automation_page_action` | 针对当前页面实例执行页面级读写，可等待选择器或时间 |
| `automation_viewport_action` | 执行滚动、真机调试或关闭工具；不支持 tap/input |
| `automation_game_action` | 小游戏画布触摸：`tap` / `swipe` / `touch*`；默认画布坐标，也可用截图坐标 |
| `automation_evaluate` | 在当前小程序或小游戏运行时执行一段 JS 函数字符串；会实际执行代码 |
| `automation_wx_api` | 调用、mock 或恢复 wx API（主归属 debugger；automator 限流程内调用） |
| `automation_testaccount` | 管理小程序测试号与登录 ticket |
| `automation_generate_script` | 把已记录调用生成可用 node 运行的 automator 脚本 |

## debugger

| 命令 | 摘要 |
|------|------|
| `get_simulator_console` | 对 console 缓冲区执行 grep 过滤并返回命中行；`command` 是 grep 字符串 |
| `get_simulator_network` | 对 network 缓冲区执行 grep 过滤并返回命中行 |
| `simulator_screenshot` | 截图；返回路径和图片尺寸，默认优化尺寸（主归属 debugger；automator 可借用） |
| `automation_wx_api` | 调用、mock 或恢复 wx API（主归属 debugger） |
| `debug_clear_cache` | 清理当前项目的本地调试缓存，会影响当前调试上下文 |

## cloudbase-operator

| 命令 | 摘要 |
|------|------|
| `cloud_env_list` | 只读列出当前项目或 AppID 可用的云环境 |
| `cloud_fn_list` | 只读列出指定云环境中的云函数 |
| `cloud_fn_info` | 只读查询指定云函数的详情和状态 |
| `cloud_fn_deploy` | 按目录路径完整部署单个云函数，属于写操作；一次只允许一个目录 |
| `cloud_fn_inc_deploy` | 按目录路径增量部署变更文件或目录，属于写操作 |
| `cloud_db_read_struct` | 只读查询云数据库集合与索引结构 |
| `cloud_db_write_struct` | 修改集合结构（创建/删除集合、管理索引），属于写操作 |
| `cloud_db_read_doc` | 只读查询云数据库集合文档，支持条件、投影、排序和分页 |
| `cloud_db_write_doc` | 修改云数据库集合文档（插入/更新/删除），属于写操作 |
| `cloud_query_storage` | 只读查询云存储文件列表、文件信息、临时下载链接或文本内容 |
| `cloud_manage_storage` | 管理云存储文件（上传/下载/删除）；上传/删除属于写操作 |
| `cloud_query_msg_push` | 只读查询消息推送配置或合法事件约束 |
| `cloud_manage_msg_push` | 管理消息推送配置（订阅/退订/启停/确保云函数或云托管模式/设置容器回调），属于写操作 |

## 共享命令的主归属

| 命令 | 主归属 | 借用规则 |
|------|--------|----------|
| `automation_runtime_info` | initializer | automator / debugger 只读上下文，勿当“开窗”替代 |
| `simulator_screenshot` | debugger | automator 可在流程内取证；截图统一用它 |
| `automation_wx_api` | debugger | automator 限流程内 mock/调用 |
| `simulator_refresh` | compiler | debugger 可借用刷新；勿无差别反复刷 |
| `polling_task_result` | initializer | 任意 skill 查询需要用户交互的异步任务结果 |
