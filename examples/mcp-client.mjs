#!/usr/bin/env node
// 在 Docker/WSL 容器或局域网另一台机器上调用 bridge。
// 依赖：npm i @modelcontextprotocol/sdk
// 运行：
//   BRIDGE_URL=http://host.docker.internal:8787/mcp PROJECT='C:\work\miniprogram' \
//     node examples/mcp-client.mjs

import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";

const endpoint = process.env.BRIDGE_URL ?? "http://host.docker.internal:8787/mcp";
const project = process.env.PROJECT ?? "C:\\work\\miniprogram";

const client = new Client({ name: "wechatide-bridge-demo", version: "1.0.0" });
await client.connect(new StreamableHTTPClientTransport(new URL(endpoint)));

// 1. 原生 CLI：打开自动化端口（幂等）。tool 就是 CLI 子命令 auto；
//    --auto-port 可省略，省略时用 bridge 的 -auto-port（默认 9420）。
//    返回的 wsEndpoint 直接给 miniprogram-automator 的 connect()。
const opened = await client.callTool({
  name: "cli",
  arguments: {
    tool: "auto",
    args: ["--project", project, "--auto-port", "9420"],
  },
});
console.log("cli auto:", opened.structuredContent ?? opened.content);

// 2. 读 cli 参考文档（不传 path 列文件，传 path 读内容）。
const cliFiles = await client.callTool({ name: "cli_skill", arguments: {} });
console.log("cli files:", cliFiles.structuredContent?.files);

const cliDoc = await client.callTool({
  name: "cli_skill",
  arguments: { path: "SKILL.md" },
});
console.log("cli SKILL.md:", cliDoc.structuredContent?.content.slice(0, 200));

// 3. 主技能入口（路由说明）。
const bridgeDoc = await client.callTool({
  name: "wechatide_bridge_skill",
  arguments: { path: "SKILL.md" },
});
console.log("bridge SKILL.md:", bridgeDoc.structuredContent?.content.slice(0, 120));

// 4. 原生 CLI 的其他命令同样一次转发一次执行。
const closed = await client.callTool({
  name: "cli",
  arguments: { tool: "close", args: ["--project", project] },
});
console.log("cli close exitCode:", closed.structuredContent?.exitCode);

// 5. wechatide：把一次 wechatide 调用转发到宿主机。
const status = await client.callTool({
  name: "wechatide",
  arguments: {
    client: "wechatide-bridge-demo",
    tool: "check_wechatide_status",
    args: ["--skill-version", "0.3.11"],
  },
});
console.log("wechatide exitCode:", status.structuredContent?.exitCode);
console.log("wechatide stdout:", status.structuredContent?.stdout);

// 6. 三组内容都注册为 resources：wechatide-bridge 1 + cli 1 + wechatide 25。
const resources = await client.listResources();
console.log("resources:", resources.resources.length);

await client.close();
