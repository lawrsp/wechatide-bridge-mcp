---
name: debugger
description: >-
  排查小程序/小游戏运行问题：console/network 日志、模拟器截图、运行时状态、
  wx API 诊断、清缓存。用户提到报错日志、接口失败、截图取证、模拟器卡住时使用。
  不负责编译构建、预览上传或云资源变更。
---

# debugger

## 用途

采集最小证据集，归因并给出下一步。默认优先只读诊断，不无差别刷新或重启。

本 skill 使用统一命令面；截图、日志、运行时和 wx API 诊断都归在这里，不区分底层实现。

## 工作流

1. 读运行时：`automation_runtime_info`（主归属 `initializer`，此处只读）。
2. 按需取 console、network、截图。
3. 归类问题，给出 `issueClass`、`likelyCause`、`recoveryPath`、`nextActions`。
4. 怀疑模拟器僵死时，再借 `compiler` 的 `simulator_refresh`；成功不等于编译通过。

## 命令

| 意图 | 命令 | 说明 |
|------|------|------|
| console 日志 | `get_simulator_console` | `command` 必须是 grep，例如 `grep -i error`；全量用 `grep -n .` |
| network 日志 | `get_simulator_network` | 同上；获取全部请求记录用 `grep -n .` |
| 截图取证 | `simulator_screenshot` | **唯一推荐截图命令**；优先 `waitForSelector` |
| 当前页/页栈 | `automation_runtime_info` | 只读；用 `--action pageStack\|currentPage\|systemInfo` 选择内容 |
| wx API 诊断/mock | `automation_wx_api` | **主归属本 skill** |
| 清调试缓存 | `debug_clear_cache` | 必填 `--action`；会影响当前调试上下文 |
| 刷新模拟器 | `simulator_refresh` | 主归属 `compiler`；此处只借用 |

精确参数见 [references/tools.yaml](../references/tools.yaml) 或 `--help`。

## 示例

```bash
webridge get_simulator_console --project "C:\work\app" --command "grep -i error" --client <clientName>
webridge get_simulator_network --project "C:\work\app" --command "grep -n ." --client <clientName>
webridge simulator_screenshot --project "C:\work\app" --wait-for-selector .submit-btn --client <clientName>
webridge automation_wx_api --project "C:\work\app" --action call --method wx.getSystemInfoSync --client <clientName>
```

注意：`command` 不要传 `"all"`；返回空字符串表示无匹配行，不等于 console 为空。

## 问题类型

`runtime-exception` | `network-failure` | `preview-blocked` | `automation-mismatch` | `environment-not-ready` | `simulator-state-error`

## 建议输出

`summary` / `issueClass` / `symptom` / `evidence` / `likelyCause` / `recoveryPath` / `nextActions`

## 边界

- 不要无差别反复 `simulator_refresh`。
- 不要隐式修改测试号、开启远程调试或退出开发者工具。
- 截图统一用 `simulator_screenshot`，不要另造截图方式。
- 只做诊断和取证，不顺手做上传、云写或项目删除。

## 失败快表

| 情况 | 处理 |
|------|------|
| 窗口未开 / 项目错误 | 先经 `initializer` 开窗；项目错误按 [项目错误后置处理](../references/project-tool-error-guide.md) |
| grep 结果为空 | 说明无匹配行；可放宽 pattern 或改用 `grep -n .`，不等于“没有日志系统” |
| 截图失败 | 确认窗口已开和 selector 正确；用 `simulator_screenshot` 重试 |
| 清缓存后仍异常 | 记入 evidence；移交 `compiler`，或说明需要用户手动确认 |
| 怀疑版本/环境问题 | 先按 [运行前检查](../references/environment-readiness.md) 判断；需要安装/更新时告知用户，本技能包不处理 |

## 移交

| 目标 | 还需 |
|------|------|
| automator | 复现步骤、稳定 selector、issueClass |
| compiler | 需要 refresh 或 open_page 的路径 |
| previewer | 属预览阻断时：`project` 和现象 |
| cloudbase-operator | 云调用失败且需看云端资源时：AppID、云环境、函数名 |
| 结束 | 完整诊断输出字段 |
