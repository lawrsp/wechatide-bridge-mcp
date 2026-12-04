---
name: automator
description: >-
  小程序/小游戏自动化：打开自动化端口、页面点击/输入/滚动/导航/断言、画布触摸、
  运行时执行表达式、生成 automator 脚本。小程序走 selector / 页面栈；小游戏走画布坐标触摸。
  用户要点按钮、填表、页面验证、跑自动化测试、连接 miniprogram-automator 时使用。
  不负责 console/network 深度排查。
---

# automator

## 用途

打开自动化端口，并在当前项目内做确定性的 UI 操作与验证。先按 `compileType` 分流：

- `miniprogram` → 小程序：selector、页面栈、page data。
- `game` / `gamePlugin` → 小游戏：画布坐标触摸。

二者工具集不同，不要混用。本 skill 使用统一命令面；端口命令的参数见下方「打开自动化端口」，其余动作枚举与参数以 `--help` / [references/tools.yaml](../references/tools.yaml) 为准。

---

## 打开自动化端口

### 何时使用

- 你在客户端跑 `miniprogram-automator`，微信开发者工具在宿主机上。
- 需要打开、复用或重新打开自动化端口。
- 端口断开、`automator` 关闭了自动化服务，或健康检查显示自动化端口未开。

### 前提

- 宿主机已运行 bridge 服务，客户端能访问它的 MCP 地址。
- 项目路径必须是**宿主机能访问的绝对路径**；容器内路径宿主机看不到。
- 宿主机上的开发者工具已登录，并在「设置 → 安全设置」中开启服务端口和 CLI/HTTP 调用。

### 命令

```bash
webridge automator --project "C:\work\app"
```

| 参数 | 必填 | 说明 |
|------|------|------|
| `--project` | 是 | 宿主机上的项目绝对路径 |
| `--auto-port` | 否 | 自动化端口，省略时用服务端默认端口（9420） |
| `--auto-account` | 否 | 指定自动化使用的账号 |

`--trust-project` 会被拒绝（安全原因）。

### 返回

```json
{
  "open": true,
  "port": 9420,
  "wsEndpoint": "ws://<bridge-host>:9420",
  "project": "C:\\work\\app",
  "alreadyOpen": false,
  "launched": true,
  "elapsedMs": 4200
}
```

### 连接（客户端执行）

```js
const automator = require('miniprogram-automator')
const miniProgram = await automator.connect({ wsEndpoint })
```

`wsEndpoint` 是给客户端 `automator.connect()` 用的地址；不要在客户端用 `127.0.0.1:9420`。连接断开或端口关闭后，重新执行打开自动化端口命令，再重新连接。

### 注意

- 幂等：同一项目、同一端口已经打开时直接返回 `alreadyOpen: true`，不会重复打开。
- 一个开发者工具实例同一时间只自动化一个项目。端口已为 A 打开时请求 B 会报错；先关闭 A 的窗口或断开自动化，再打开 B。
- `alreadyOpen` 且 `project` 为空时，无法验证端口属于谁；连接后先做一次项目特有断言。
- 一个 bridge 服务不支持多项目并发；真要并行，需要多个开发者工具实例（独立安装副本、独立 user-data 目录、各自端口）和多个 bridge 实例。

---

## 小程序

### 工作流

1. 解析目标流程 → 导航/交互 → 采集证据 → 给出 pass/fail 摘要。
2. “等 → 再点/再跳”用命令自带的 `waitForSelector` / `wait`，不要拆成单独的等待命令。
3. 不确定选择器时，先用 `automation_page_action` 的 `querySelectorAll` 核对。
4. 截图统一用 `simulator_screenshot`（主归属 `debugger`，自动化流程内可借用）。

### 命令

| 意图 | 命令 | 说明 |
|------|------|------|
| 页面导航 | `automation_navigate` | 不负责页面断言；可先等待选择器/时间 |
| 点击/输入/长按/读文本/样式/触摸 | `automation_element_action` | 元素用 `selector`；`tap`/`touch*`/`longpress` 也可只传 `x`/`y` 坐标 |
| 读/写 page data、querySelector、callMethod | `automation_page_action` | 页面级读写 |
| 页面滚动、真机调试、关闭工具 | `automation_viewport_action` | 支持 `pageScrollTo` / `remote` / `close` |
| 执行受控表达式 | `automation_evaluate` | 会实际执行代码，不是只读查询 |
| 调用/mock wx API | `automation_wx_api` | 主归属 `debugger`；此处限流程内 mock/调用 |
| 测试号 / ticket | `automation_testaccount` | 列出测试号、获取/设置/刷新 ticket |
| 生成脚本草稿 | `automation_generate_script` | 生成后需人工检查 |
| 截图 | `simulator_screenshot` | 优先用 `waitForSelector` |
| 运行时页栈/当前页 | `automation_runtime_info` | 主归属 `initializer`，此处只读；用 `--action` 选择页栈/当前页/系统信息 |

### 示例

```bash
webridge automation_element_action --project "C:\work\app" --selector button --action tap --wait-for-selector button --client <clientName>
webridge automation_element_action --project "C:\work\app" --action tap --x 195 --y 471 --client <clientName>
webridge automation_page_action --project "C:\work\app" --action querySelectorAll --selector button --client <clientName>
webridge simulator_screenshot --project "C:\work\app" --path <hostOutputPath> --client <clientName>
```

### 边界

- 元素交互只用 `automation_element_action`，不是 `automation_viewport_action`。
- `automation_viewport_action` **不支持** tap/input。
- `tap` / `touch*` / `longpress`：传 `selector`，或传 `x` + `y`（视口 CSS 像素），**不要同时传**；其余 action 仍必须传 `selector`。
- 坐标点击可先 `simulator_screenshot` 或 `offset` 估点，再传坐标。
- 不要对小程序项目调用 `automation_game_action`。
- 生成脚本后，先在项目目录安装 `miniprogram-automator`，再用 node 运行；不传项目路径时使用录制时的项目路径。坐标触控不会生成可运行的 element.tap 语句。

### 失败快表

| 情况 | 处理 |
|------|------|
| 窗口未开 / 项目错误 | 先经 `initializer` 开窗；项目错误按 [项目错误后置处理](../references/project-tool-error-guide.md) |
| timeout / 找不到元素 | 记录步骤和当前页；用 `querySelectorAll` 核对选择器；不要盲目加长 wait 死循环 |
| 需要 console/network 归因 | 移交 `debugger`，带上复现步骤和选择器 |
| 用户拒绝（测试号等） | 停等；不要自动重试破坏性动作 |

---

## 小游戏

### 工作流

1. `simulator_screenshot` 看清目标 → 用截图或画布像素坐标触摸 → 再截图取证 → 给出 pass/fail 摘要。
2. 交互只用画布坐标或截图坐标，不用 WXML selector、页面导航或 page data。
3. 等待只用可选的 `wait`（秒）；小游戏没有 `waitForSelector`。
4. 从截图取点时，先截图，再让触摸命令带 `--coordinate-space image` 和截图返回的宽高。

### 命令

| 意图 | 命令 | 说明 |
|------|------|------|
| 画布 tap / swipe / touch\* | `automation_game_action` | 默认画布坐标；也可用截图坐标 |
| 运行时执行表达式 | `automation_evaluate` | `wx.*` 等；不要依赖页面栈或 WXML |
| 调用/mock wx API | `automation_wx_api` | 主归属 `debugger`；此处限流程内调用 |
| 测试号 / ticket | `automation_testaccount` | 测试号与 ticket 管理 |
| 截图 | `simulator_screenshot` | 统一截图命令 |

**不要用**（小游戏无页面栈 / WXML）：`automation_navigate`、`automation_element_action`、`automation_page_action`、`automation_runtime_info`、`automation_generate_script`。

### 示例

```bash
webridge simulator_screenshot --project "C:\work\app" --client <clientName>
webridge automation_game_action --project "C:\work\app" --action tap --x 120 --y 340 --client <clientName>
webridge automation_game_action --project "C:\work\app" --action tap --x 240 --y 680 --coordinate-space image --image-width 750 --image-height 1334 --client <clientName>
webridge automation_game_action --project "C:\work\app" --action swipe --start-x 20 --start-y 400 --end-x 300 --end-y 400 --duration 300 --client <clientName>
webridge automation_evaluate --project "C:\work\app" --fn-source "function(){ return wx.getSystemInfoSync() }" --client <clientName>
```

### 边界

- 触摸只用 `automation_game_action`；误用 selector / navigate 时停止并改回本命令。
- `automation_evaluate` 可执行 `wx.*` 等表达式；小游戏不要写依赖 `getCurrentPages` 或 Page 的代码。
- `coordinateSpace=image` 时，`x`/`y`/`startX`/`startY`/`endX`/`endY` 均为截图像素，且必须带与参考图一致的 `imageWidth`/`imageHeight`；工具按当前画布尺寸换算，agent 不要自己算 scale。
- 默认 `coordinateSpace=canvas`（或不传）时，上述坐标为画布逻辑坐标。
- 需要重新编译时走 `compiler` 的 `simulator_refresh`，不是 `simulator_open_page` / `compile_wxml`。

### 失败快表

| 情况 | 处理 |
|------|------|
| 窗口未开 / 项目错误 | 先经 `initializer` 开窗；项目错误按 [项目错误后置处理](../references/project-tool-error-guide.md) |
| 误用 selector / navigate / page_action | 停止；改用 `automation_game_action` |
| 触摸无反馈 | 核对坐标空间（canvas vs image）和 image 尺寸；补截图；移交 `debugger` 看 console |
| 需要 console/network 归因 | 移交 `debugger`，带上复现步骤和坐标 |
| 用户拒绝（测试号等） | 停等；不要自动重试破坏性动作 |

---

## 移交

| 目标 | 还需 |
|------|------|
| debugger | 失败步骤；小程序带当前页/选择器，小游戏带坐标；已采集截图路径 |
| compiler | 小程序：需重新编译的页面；小游戏：`simulator_refresh` |
| 结束 | pass/fail 摘要与关键证据 |
