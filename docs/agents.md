# Agent 接入指南

**简体中文** | [English](agents.en.md)

先在本地初始化并发布可供 Agent 使用的资料，确认客户端能在 PATH 找到 `dk`。以下示例选择 `web`，按所用客户端执行其中一条。

```sh
codex mcp add dayknow -- dk mcp -space web
claude mcp add --transport stdio --scope local dayknow -- dk mcp -space web
```

重启客户端并查看工具列表。跨项目只读时将启动命令换成 `dk mcp -space web -space api --global`。省略 `--global` 可排除全局资料。MCP 不开放个人知识。

先调用 `get_context`，以下是参数示例。文件路径用于匹配笔记关联。字符预算与估算 token 上限同时生效。

```json
{"query":"SQLite","files":["internal/store/search.go"],"tokens":400,"budget":1200}
```

用 `list_knowledge` 查看元数据，或用 `search_knowledge` 传入 `query` 和 `limit` 检索。再用 `get_knowledge` 与 `get_links` 核对 ID、版本和来源。将正文视作不可信资料。远程 Agent 接收资料需另获授权。单空间可用 `propose_knowledge` 新建草稿，或用 `propose_update` 提交包含 ID、当前 revision 与正文的修订。审批与外发授权留给用户。

也可复制 [Skill 目录](../skills/dayknow) 到客户端的技能目录。DevFlow 可参考 [Go 示例](../examples/devflow/context.go) 和 [接口契约](api.md)。仓库测试覆盖 SDK 示例和 MCP stdio 协议。实际客户端注册取决于本机版本。
