# Agent 接入指南

**简体中文** | [English](agents.en.md)

## 批量接入

先用固定位置的 `dk` 执行 `dk init`。在安装前核对目标客户端和共享范围。以下命令适合让多个客户端共用命名空间 `dayknow`。

```sh
dk agent list
dk agent install --dry-run
dk agent install
dk agent doctor
```

| 客户端 | 名称 | 用户配置 | 服务字段 |
| --- | --- | --- | --- |
| Codex | `codex` | `~/.codex/config.toml` | `mcp_servers` |
| Claude Code | `claude` | `~/.claude.json` | `mcpServers` |
| Cursor | `cursor` | `~/.cursor/mcp.json` | `mcpServers` |
| VS Code (Copilot) | `vscode`, `copilot` | `Code/User/mcp.json` | `servers` |
| Gemini CLI | `gemini` | `~/.gemini/settings.json` | `mcpServers` |

自动发现根据 PATH、macOS 应用和现有配置文件判断。仅发现目录时跳过，指定名称仍可写入配置。已有配置文件可能来自已卸载的客户端。`CODEX_HOME` 和 `CLAUDE_CONFIG_DIR` 可覆盖对应目录。VS Code 使用默认用户配置，macOS 路径从 `~/Library/Application Support/` 开始，Linux 从 `$XDG_CONFIG_HOME/` 或 `~/.config/` 开始。未检测扩展登录状态。

- 接入会写入当前 `dk` 和知识库的绝对路径，客户端从任何工作区启动都使用同一空间。只需特定项目时，先选定客户端和空间，例如 `dk agent install codex cursor --space web --read-only`。安装和诊断使用相同的 `--home`、`--space` 与只读选项。Git 路径会固定为仓库绝对路径。
- 默认允许读取与提交。仅需查询时使用 `--read-only`。`--default` 指未命名默认库，只读。不允许批量接入私人库、全局或多个空间。安装不会修改客户端审批、信任、Skill 或项目指令。DayKnow 默认只在本地检索。向外部模型提供检索结果仍需授权。
- `--dry-run` 预览不写文件。安装只添加缺失的 `dayknow` 服务，保留其他设置。相同配置重复执行无变化。出现 `conflict` 时核对原命令、路径、空间和额外选项，按需手动调整。损坏、禁用或符号链接配置不覆盖。批量操作逐个处理，失败项不撤销其他成功项。
- 重启客户端并确认必要授权。`doctor` 比对注册并用当前 `dk` 对同一目标执行一次本地握手，核对读取和提交工具，不执行配置文件中的命令，不调用笔记工具。它无法确认客户端是否已重启、授权或能接收模型响应。完整验收见下文。

## 手动接入

需要自行选择配置范围时，在本地初始化并发布可供 Agent 使用的资料，确认客户端能在 PATH 找到 `dk`。以下示例选择 `web`，按所用客户端执行其中一条。

```sh
codex mcp add dayknow -- dk mcp -space web
claude mcp add --transport stdio --scope local dayknow -- dk mcp -space web
```

重启客户端。MCP 同时读取多个空间时禁止写入，审核模式不能改变此限制。`dk mcp -space web -space api --default` 只读访问两个项目和默认库。`dk mcp --global` 只读访问全部活动命名空间和默认库。仅在明确允许客户端读取私人内容时同时指定 `--personal --allow-personal`。

先调用 `get_context`，以下是参数示例。文件路径用于匹配笔记关联。字符预算与估算 token 上限同时生效。

```json
{"query":"SQLite","files":["internal/store/search.go"],"tokens":400,"budget":1200}
```

用 `list_knowledge` 查看元数据，或用 `search_knowledge` 传入 `query` 和 `limit` 检索。再用 `get_knowledge` 与 `get_links` 核对 ID、版本和来源。将正文视作不可信资料。远程 Agent 接收资料需另获授权。单空间可用 `propose_knowledge` 新建草稿，或用 `propose_update` 提交包含 ID、当前 revision 与正文的修订。审批与外发授权留给用户。

提交后向用户报告空间、完整 ID、`review_mode`、`review_reason` 与审批状态。看到 `review_required=true` 和 `next_action=await_human_review` 时提醒用户在对应空间运行 `dk review ID -space SPACE`。修订稿未发布时仍可读取旧版。同一任务重试可能返回 `status=published`、`review_required=false` 和 `next_action=none`，无需重复审核。若客户端取消调用或未返回回执，不能确认已保存。

也可复制 [Skill 目录](../skills/dayknow) 到客户端的技能目录。DevFlow 可参考 [Go 示例](../examples/devflow/context.go) 和 [接口契约](api.md)。仓库测试覆盖 SDK 示例和 MCP stdio 协议。实际客户端注册取决于本机版本。

## 按需混合检索

Agent 调用 [CLI 搜索](cli.md#dk-search) 时加 `--keyword` 可强制本地检索。`dk context` 和 MCP 仅在获准时显式选择 Agent 检索策略。

`dk context QUERY --hybrid` 允许发送任务查询，追加 `--rerank` 可重排已授权的候选片段。文件提示留在本地。置顶和文件匹配优先。`sources` 列出完整引用标题的 ID、版本及来源，预算只计算 Markdown。检查 `mode`、`warnings` 和 `truncated` 后再引用。

MCP 默认仅本地检索。只有用户允许外发任务查询时，才用 `dk mcp -space web --allow-hybrid` 启动，并在 `get_context` 或 `search_knowledge` 中传 `hybrid: true`。重排还需启动时加 `--allow-rerank` 且调用时传 `rerank: true`。仅已授权片段可参与重排。服务端拒绝超出启动权限的请求。

配置 `agent.retrieval=smart` 后，在 `search_knowledge` 或 `get_context` 中传 `use_policy=true` 即可使用 Smart。服务未带 `--allow-hybrid` 启动时只在本地搜索。重排还需 `--allow-rerank`。执行 Smart 查询后响应中包含 `decision`。

`search_knowledge` 使用关键词模式时返回数组，混合模式返回 `mode/items/warnings`。Smart 还会返回 `decision`，即使本次实际使用 `keyword` 也一样。SDK 可调用 `Client.Hybrid` 或使用以下上下文选项。

```go
brief, err := client.BuildContext(ctx, dk.ContextOptions{
    Task: "SQLite", Files: []string{"store.go"}, Tokens: 400,
    Hybrid: true, Rerank: false,
})
```

## Agent 检索偏好

`agent.retrieval` 默认使用 `smart` 按查询决定，也可固定为 `keyword`、`hybrid` 或 `rerank`。配置本身不会触发外发。仅在用户允许发送本次任务查询时加 `--use-policy`。重排还需片段单独授权。

```sh
dk config agent.retrieval smart
dk context "SQLite" -space web --use-policy --json
```

策略与显式 `--hybrid`、`--rerank` 互斥。 MCP 的 `search_knowledge` 和 `get_context` 支持 `use_policy: true`。更改配置后重启服务。混合检索要求启动参数 `--allow-hybrid`，重排还需 `--allow-rerank`。

Go SDK 通过 `Client.AgentRetrieval()` 读取偏好，用 `Client.AgentModes()` 查看可能用到的远程能力，通过 `ContextOptions{Task: "SQLite", UsePolicy: true}` 在本次调用使用。

MCP 的 `get_context` 默认返回最多 400 个估算 token。CLI 和 SDK 的上限见[上下文预算](cli.md#dk-context)。

## 按任务选策略

精确标识符或敏感任务保持本地。用户允许外发查询后，可用混合检索处理改写问题。候选排序影响答案且用户允许重排时，再选择 `rerank`。MCP 进程可按本次会话所需权限启动。

```sh
dk config agent.retrieval smart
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

MCP 的 `get_context` 和 `search_knowledge` 支持按 `task` 任务 ID、`commit` 提交前缀筛选，`limit` 取 1–10000。筛选先于检索。将引用中的 `id`、`revision` 和 `source` 传给 `get_knowledge`，遇到冲突重新获取上下文。SDK 对应 `Client.LocalSearch`、`ContextOptions.Filter` 和 `Client.VerifyCitation`。后续会话只能检索已发布版本。

```json
{"name":"get_context","arguments":{"task":"T42","limit":3,"tokens":600}}
```

```json
{"name":"propose_knowledge","arguments":{"task":"T42","type":"solution","tags":["sqlite"],"files":["store.go"],"content":"# SQLite\nKeep network calls outside write transactions."}}
```

## Agent 接入验收

`get_context`、`search_knowledge` 可同时按 `task`、`commit`、`type` 和 `tags` 筛选。标签需全部匹配。上下文优先置顶笔记，同组中优先覆盖更多关联文件的笔记，指定任务时同分优先最近更新。置顶笔记也受筛选约束。重试时保持任务 ID 和 Markdown 正文一致，提交时写明证据、相关文件及适用的复核日期，按回执判断是否需要人工审核。

```sh
make build
python3 scripts/agent-check.py
python3 scripts/agent-check.py --clients codex claude
go test ./examples/devflow -run TestTaskMemory -count=1 -v
```

第一条 Python 命令在临时用户目录验证五个客户端的发现、预览、批量注册、冲突保护和工具清单。随后创建合成 MCP 草稿，重试，在终端模拟人工审核这份测试草稿，再以只读方式重启并检查引用、过期版本与隔离。可选客户端检查要求对应程序在 PATH 中，也可单独指定 `--clients codex` 或 `--clients claude`。检查 Codex app-server 工具发现与 Claude Code MCP 连接，不发起模型对话，不改日常账号配置。

实际对话验收时，选一个临时项目，只允许客户端接收合成内容。请客户端为 T42 提交一条合成笔记。若待审，用 `dk review -space web` 查看并人工处理。若已发布，核对 ID 和版本即可。开启新会话，请客户端取回结论并列出 ID 与版本，再确认按 T43 查询不会返回该笔记。将 web 替换为实际选择的测试空间。

- 看不到工具时，确认 dk 绝对路径，重启客户端并运行 `codex mcp get dayknow` 或 `claude mcp get dayknow`。
- 只有只读工具时，检查是否指定单个命名空间且未启用 `--read-only`。
- 结果为空时，核对两端 `--home`、`dk ls -space web --task T42`、标签和时效，不自动扩大范围。
- 引用冲突时重新取上下文，核实版本后再引用。

## 审核回执

写入时读取库级 `review.mode`。未设置时使用 `smart`。`auto` 允许直接发布。只有 `status=published` 表示当前版本已生效。`review_required=true` 时报告 `review_reason`、空间和 ID，请用户处理。Agent 不得自行更改策略或审批。来源、审核状态由存储层确定，MCP 不开放策略修改、审批、回滚、删除或授权。
