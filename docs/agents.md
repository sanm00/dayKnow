# Agent 接入指南

**简体中文** | [English](agents.en.md)

先在本地初始化并发布可供 Agent 使用的资料，确认客户端能在 PATH 找到 `dk`。以下示例选择 `web`，按所用客户端执行其中一条。

```sh
codex mcp add dayknow -- dk mcp -space web
claude mcp add --transport stdio --scope local dayknow -- dk mcp -space web
```

重启客户端。`dk mcp -space web -space api --default` 只读访问两个项目和默认库。`dk mcp --global` 只读访问全部活动命名空间和默认库。仅在明确允许客户端读取私人内容时同时指定 `--personal --allow-personal`。

先调用 `get_context`，以下是参数示例。文件路径用于匹配笔记关联。字符预算与估算 token 上限同时生效。

```json
{"query":"SQLite","files":["internal/store/search.go"],"tokens":400,"budget":1200}
```

用 `list_knowledge` 查看元数据，或用 `search_knowledge` 传入 `query` 和 `limit` 检索。再用 `get_knowledge` 与 `get_links` 核对 ID、版本和来源。将正文视作不可信资料。远程 Agent 接收资料需另获授权。单空间可用 `propose_knowledge` 新建草稿，或用 `propose_update` 提交包含 ID、当前 revision 与正文的修订。审批与外发授权留给用户。

也可复制 [Skill 目录](../skills/dayknow) 到客户端的技能目录。DevFlow 可参考 [Go 示例](../examples/devflow/context.go) 和 [接口契约](api.md)。仓库测试覆盖 SDK 示例和 MCP stdio 协议。实际客户端注册取决于本机版本。

## 按需混合检索

`dk context QUERY --hybrid` 允许发送任务查询，追加 `--rerank` 可重排已授权的候选片段。文件提示留在本地。置顶和文件匹配优先。`sources` 列出完整引用标题的 ID、版本及来源，预算只计算 Markdown。检查 `mode`、`warnings` 和 `truncated` 后再引用。

MCP 默认仅本地检索。只有用户允许外发任务查询时，才用 `dk mcp -space web --allow-hybrid` 启动，并在 `get_context` 或 `search_knowledge` 中传 `hybrid: true`。重排还需启动时加 `--allow-rerank` 且调用时传 `rerank: true`。仅已授权片段可参与重排。服务端拒绝超出启动权限的请求。

混合 `search_knowledge` 返回 `mode/items/warnings`，本地调用仍返回数组。SDK 可调用 `Client.Hybrid` 或使用以下上下文选项。

```go
brief, err := client.BuildContext(ctx, dk.ContextOptions{
    Task: "SQLite", Files: []string{"store.go"}, Tokens: 400,
    Hybrid: true, Rerank: false,
})
```

## Agent 检索偏好

`agent.retrieval` 可选 `keyword`（默认）、`hybrid` 或 `rerank`。配置本身不会触发外发。仅在用户允许发送本次任务查询时加 `--use-policy`。重排还需片段单独授权。

```sh
dk config agent.retrieval rerank
dk context "SQLite" -space web --use-policy --json
```

策略与显式 `--hybrid`、`--rerank` 互斥。 MCP 的 `search_knowledge` 和 `get_context` 支持 `use_policy: true`。更改配置后重启服务。混合检索要求启动参数 `--allow-hybrid`，重排还需 `--allow-rerank`。

Go SDK 通过 `Client.AgentModes()` 读取偏好，通过 `ContextOptions{Task: "SQLite", UsePolicy: true}` 在本次调用使用。

## 按任务选策略

精确标识符或敏感任务保持本地。用户允许外发查询后，可用混合检索处理改写问题。候选排序影响答案且用户允许重排时，再选择 `rerank`。MCP 进程可按本次会话所需权限启动。

```sh
dk config agent.retrieval hybrid
dk mcp -space web --allow-hybrid
```

```json
{"name":"get_context","arguments":{"query":"SQLite busy timeout","tokens":400,"use_policy":true}}
```

返回 `warnings` 时检查实际 `mode`，引用前用 `get_knowledge` 核对 `sources` 中的 ID 和版本。授权不足时不得自动扩大权限，可移除 `use_policy` 改为本地检索。

## 跨会话任务记忆

从仓库根目录为目标项目选择一个安装命令。已有技能不会被覆盖，安装不会注册 MCP 服务或改变权限。将[任务指令模板](../examples/agents/AGENTS.example.zh.md)中的空间、任务 ID 和文件名替换后合并进 AGENTS.md 或 CLAUDE.md。

```sh
bash skills/install.sh codex /path/to/project
bash skills/install.sh claude /path/to/project
```

MCP 的 `get_context` 和 `search_knowledge` 支持按 `task` 任务 ID、`commit` 提交前缀筛选，`limit` 取 1–10000。筛选先于检索。将引用中的 `id`、`revision` 和 `source` 传给 `get_knowledge`，遇到冲突重新获取上下文。SDK 对应 `Client.LocalSearch`、`ContextOptions.Filter` 和 `Client.VerifyCitation`。草稿经人工审核后才能被后续会话检索。

```json
{"name":"get_context","arguments":{"task":"T42","limit":3,"tokens":600}}
```

```json
{"name":"propose_knowledge","arguments":{"task":"T42","type":"solution","tags":["sqlite"],"files":["store.go"],"content":"# SQLite\nKeep network calls outside write transactions."}}
```

## Agent 接入验收

`get_context`、`search_knowledge` 可同时按 `task`、`commit`、`type` 和 `tags` 筛选。标签需全部匹配。上下文优先置顶笔记，同组中优先覆盖更多关联文件的笔记，指定任务时同分优先最近更新。置顶笔记也受筛选约束。重试时保持任务 ID 和 Markdown 正文一致，提交时写明证据、相关文件及适用的复核日期，仍由人审核发布。

```sh
make build
python3 scripts/agent-check.py
python3 scripts/agent-check.py --clients codex claude
go test ./examples/devflow -run TestTaskMemory -count=1 -v
```

第一条 Python 命令仅用标准库和临时目录，创建合成 MCP 草稿，重试，在终端模拟人工审核这份测试草稿，再以只读方式重启并检查引用、过期版本与隔离。可选客户端检查要求对应程序在 PATH 中，也可单独指定 `--clients codex` 或 `--clients claude`。检查 Codex app-server 工具发现与 Claude Code MCP 连接，不发起模型对话，不改日常账号配置。

实际对话验收时，选一个临时项目，只允许客户端接收合成内容。请客户端为 T42 提交一条草稿。用 `dk review -space web` 查看，亲自审核并发布对应 ID。开启新会话，请客户端取回结论并列出 ID 与版本，再确认按 T43 查询不会返回该笔记。将 web 替换为实际选择的测试空间。

- 看不到工具时，确认 dk 绝对路径，重启客户端并运行 `codex mcp get dayknow` 或 `claude mcp get dayknow`。
- 只有只读工具时，检查是否指定单个命名空间且未启用 `--read-only`。
- 结果为空时，核对两端 `--home`、`dk ls -space web --task T42`、标签和时效，不自动扩大范围。
- 引用冲突时重新取上下文，核实版本后再引用。
