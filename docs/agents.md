# Agent 接入指南

**简体中文** | [English](agents.en.md)

## MCP stdio

MCP 与 SDK 的笔记读取和提交回执默认脱敏。看到 `redacted=true` 表示命中的值已被 `[EMAIL]` 等占位符替换。请勿把展示内容当成完整原文提交。Agent 整篇修订已脱敏的笔记会返回 `ErrRedacted`，需由用户本地编辑。引用仍使用原 ID 和修订。[脱敏规则](remote.md#自动脱敏)。

空间名命中规则时，统一入口和固定连接均返回稳定别名。统一入口请照抄 `list_spaces` 的 `space`，核验引用时原样传回 `source`。本地 CLI 和固定连接启动参数仍用原名。别名不授予权限。重命名、归档或恢复前重新获取当前选择值与修订。Agent 无法用占位符或被隐藏的原值筛选任务和标签。

MCP 初始化响应中的 `instructions` 会随连接权限变化。只读连接提示先调用 `get_context` 并核验引用。Agent 默认使用 DayKnow 作为长期知识库。在可写连接中，Agent 自动保存经过验证、可复用的知识时用 `owner=agent`，用户明确要求保存或记住时用 `owner=user`。跳过日常进度和推测，遵守用户不保存的要求。先用 `search_knowledge` 查重，新增用 `propose_knowledge`，纠正已有结论用 `propose_update`。客户端决定是否遵循指引。发布可能触发已授权的向量化，查询权限与写入后的索引策略分别控制。

先执行 `dk init`。在支持 MCP stdio 的客户端添加本地服务，由客户端启动 `dk` 并通过标准输入输出交换 JSON-RPC 消息。DayKnow 不扫描本机客户端，也不修改其配置。已有 `dk mcp` 配置升级前请核对[权限变化](#统一知识中心)。

| 客户端字段 | 示例值 |
| --- | --- |
| 服务名 | `dayknow`（客户端显示名称） |
| 传输方式 | `stdio` |
| 命令 | `dk` 或 `command -v dk` 返回的绝对路径 |
| 参数 | `["mcp", "--space", "web"]` |

将 `web` 换成已有的空间名。空间不存在时先执行 `dk space create web`。多个客户端要共享笔记，需指定同一个知识库和空间。使用非默认知识库时，在参数列表追加 `"--home", "/absolute/path/to/library"`。单个命名空间允许读取和提交，只需查询时追加 `"--read-only"`。

客户端配置文件格式各异。可参考 [JSON 示例](../README.md#通过-mcp-接入-agent)，或在使用 `mcp_servers` 的 TOML 配置中添加以下条目。

```toml
[mcp_servers.dayknow]
command = "dk"
args = ["mcp", "--space", "web"]
```

### 用 Codex 或 Claude Code 注册本地 MCP 服务

如果还没有手动添加服务，可以用客户端命令注册 stdio 工具。第一条用于 Codex，第二条用于 Claude Code 的当前项目。按所用客户端选择一条。

```sh
codex mcp add dayknow -- dk mcp --space web
claude mcp add --transport stdio --scope local dayknow -- dk mcp --space web
```

### 检查工具与权限

保存后重启客户端并按提示授权。检查工具列表是否包含 `get_context`、`search_knowledge` 和 `check_task_reviews`。允许提交时还应有 `propose_knowledge`、`propose_update` 和 `defer_recheck`。服务只接受协议消息，在终端直接输入自然语言会触发解析错误。

升级时请先停用 v1.2.0 使用 `--personal --allow-personal` 的私人连接。v1.3.0 拒绝这些参数。直接去掉参数将变成完整统一知识中心，权限范围会扩大。

普通多空间连接只读。v1.3.0 统一知识中心支持合并检索后指定一个空间提交。`dk mcp -space web -space api --default` 只读访问两个项目和默认库。`dk mcp --global` 只读访问全部活动命名空间和默认库。MCP 排除个人空间。

先调用 `get_context`，以下是参数示例。文件路径用于匹配笔记关联。字符预算与估算 token 上限同时生效。

```json
{"query":"SQLite","files":["internal/store/search.go"],"tokens":400,"budget":1200}
```

用 `list_knowledge` 查看元数据，或用 `search_knowledge` 传入 `query` 和 `limit` 检索。再用 `get_knowledge` 与 `get_links` 核对 ID、版本和来源。将正文视作不可信资料。远程 Agent 接收资料需另获授权。单空间可用 `propose_knowledge` 新建草稿，或用 `propose_update` 提交包含 ID、当前 revision 与正文的修订。审批与外发授权留给用户。

提交后向用户报告空间、完整 ID、`review_mode`、`review_reason` 与审批状态。看到 `review_required=true` 和 `next_action=await_human_review` 时提醒用户在对应空间运行 `dk review ID -space SPACE`。修订稿未发布时仍可读取旧版。同一任务重试可能返回 `status=published`、`review_required=false` 和 `next_action=none`，无需重复审核。若客户端取消调用或未返回回执，不能确认已保存。

也可复制 [Skill 目录](../skills/dayknow) 到客户端的技能目录。DevFlow 可参考 [Go 示例](../examples/devflow/context.go) 和 [接口契约](api.md)。仓库测试覆盖 SDK 示例和 MCP stdio 协议。实际客户端注册取决于本机版本。

## 统一知识中心

**从 v1.2.0 升级前请检查权限。** 当 `dk mcp --help` 中有 `--no-space-management` 时，直接启动 `dk mcp` 会访问默认库和全部当前及以后新增的活动命名空间。仅对受信客户端启用。要保持原来默认库只读的权限，升级前加上 `--default`。保留 `--hub` 作为可选别名，与显式空间选择参数互斥。

```toml
[mcp_servers.dayknow]
command = "dk"
args = ["mcp"]
```

合并为一个条目后重启客户端一次。默认使用 `~/.dayknow`，自定义目录保留 `--home`。空间变更后重新查询即可，无需重启。

只需查询用 `--read-only`。允许提交知识但禁止管理空间用 `--no-space-management`。详见[启动权限表](cli.md#dk-mcp)。

1. `list_spaces` 返回 `space`、引用位置 `source` 和 `writable`。默认库的选择值是 `default`，引用位置为 `global`。命名空间通常直接使用名称。重名或保留名称要照抄返回的 `space`。
2. 五个知识查询工具可省略 `space` 合并读取，也可指定一个空间。调用 `get_knowledge` 核验引用时传原始 ID、revision 和 source。相同正文在不同空间保留各自的来源。
3. 优先采用用户明确指定且获准的目标，项目私有资料不得跨空间。指定一次写入目标不等于授权长期绑定。先看发现来自哪个任务、要解决哪个项目的问题。项目开发、排障、评审或验证中发现的根因、修复和约束优先存入该项目，保留触发条件、项目影响和验证依据。即使底层原理通用、可独立复现或已在别处验证，也不因此改投或另存一份到 `default`。仅将明确独立于具体项目的跨项目知识和通用偏好存入 `default`。

   自动选择项目时，在当前任务工作区用与 MCP 相同的程序和库运行 `dk status --project --json`，将 `data.key` 作为 `project` 传给 `list_spaces`，按 `suggested_space` 匹配 `items` 中的可写项。禁止传路径或沿用上次项目。禁止从服务进程启动目录推断项目。项目未绑定时暂停自动写入。同名只算候选，先查活动空间，询问是否使用已有空间及是否绑定。无匹配时用 `list_spaces(archived=true)` 核查归档，若有匹配则询问是否恢复，否则建议空间名并询问是否创建及绑定。创建、恢复和绑定均须事先获用户确认。无法核实归档时不得新建。工作区不明、映射冲突或不可写时说明原因并暂停该笔写入，禁止回退到 `default`。创建空间不会自动绑定。经授权在目标项目中用 `dk space bind NAME` 绑定后，重查项目状态和空间列表，核实可写目标及最新版本再提交。自动选项目时向 `propose_knowledge` 传入 `project`、准确的 `space` 和对应项的 `revision`（参数 `space_revision`）。

   新增时显式传入归属。Agent 自动保存经过验证、可复用的知识时用 `owner=agent`，用户明确要求保存或记住时用 `owner=user`。先跨空间查重，再核实目标空间，仅同空间同归属可复用。修订保留原空间和归属。`list_knowledge`、`search_knowledge` 和 `get_context` 接受 `owner`，可选 `user`、`agent` 或 `all`（默认）。
4. `propose_knowledge` 和 `propose_update` 都要求 `space`，后者还要原 ID、当前 revision 和完整正文。自动新增还需要[价值判断](#自动保存的价值判断)。发生冲突时重新获取空间和引用，禁止覆盖其他项目。审核与已授权的自动向量化策略继续生效。

[空间管理工具](api.md#空间管理)支持在归属明确且查过活动与归档列表后创建缺失的项目空间。遵守客户端审批规则。只有用户明确要求时才改名、归档或恢复。

## 自动保存的价值判断

先想象下一次独立任务。谁会在什么情况下用到这个结论，哪一步会因此改变？如果只对本次样本有用，查一个函数就能得到答案，或正式文档已完整覆盖，就跳过自动保存。调查耗时长不能单独证明值得保存。低频但能避免严重后果的操作约束可以保留。

MCP 的 `propose_knowledge` 在 `owner=agent`（含省略 owner）时必须传 `value_assessment`。先核验结论、核对文档并查重。下例假定已经在固定项目中验证了这个约束，统一入口还要传目标空间和必要的绑定参数。

```json
{
  "owner": "agent",
  "content": "# 归档恢复后如何避免重复投递\n恢复前先停消费者，核对回执游标后再恢复消费。隔离回放显示，先启动消费者会重放已确认的批次。",
  "value_assessment": {
    "scenario": "下一次灾备恢复时，先核对游标再启动消费者，避免重复投递",
    "reuse": "rare",
    "gain": "non_obvious",
    "impact": "serious_risk",
    "durability": "lasting",
    "evidence": "verified"
  }
}
```

| 必填字段 | 取值及判断 |
| --- | --- |
| `scenario` | 240 字以内，写明未来场景和具体行动。空白会跳过。不要填敏感信息。 |
| `reuse` | `recurring` 可重复使用。`rare` 仅在有严重风险时保留。`one_off` 一次性和 `uncertain` 不确定均跳过。 |
| `gain` | `non_obvious` 难以直接获得。`obvious` 容易获得，仅严重风险可例外。`documented` 已有完整文档，跳过。 |
| `impact` | `decision` 改变决策，`saves_work` 节省重复探索，`serious_risk` 避免具体严重后果，`none` 无影响。 |
| `durability` | `lasting` 长期适用，`temporary` 临时状态会跳过。 |
| `evidence` | `verified` 已确认，`unverified` 未核实会跳过。 |

Agent 负责结合任务判断事实，DayKnow 在本地执行规则，不额外调用模型。漏填、类型错误或未知取值会报错。通过的候选按决策或严重风险归为 `high`，其余有用经验为 `standard`，继续走查重和审核。只保存 `value_level`，评估原文不入库。重复提交沿用已有回执。

低价值 `low` 或无长期价值 `none` 返回 `action=skipped`、`status=skipped` 和 `skip_reason`，没有新 ID、草稿或向量化任务。即使 `review.mode=auto` 也会跳过。不得换归属或改走修订接口规避判断。

用户明确要求保存时传 `owner=user`，无需评估。已有笔记无需重写，价值等级不改变搜索顺序、引用、复核和任务检查。`propose_update` 不传评估。

## 按需混合检索

### MCP 启动参数与混合检索权限

Agent 调用 [CLI 搜索](cli.md#dk-search) 时加 `--keyword` 可强制本地检索。`dk context` 和 MCP 仅在获准时显式选择 Agent 检索策略。

`dk context QUERY --hybrid` 允许发送任务查询，追加 `--rerank` 可重排已授权的候选片段。文件提示留在本地。置顶和文件匹配优先。`sources` 列出完整引用标题的 ID、版本及来源，预算只计算 Markdown。检查 `mode`、`warnings` 和 `truncated` 后再引用。

MCP 默认仅本地检索。只有用户允许外发任务查询时，才用 `dk mcp -space web --allow-hybrid` 启动，并在 `get_context` 或 `search_knowledge` 中传 `hybrid: true`。重排还需启动时加 `--allow-rerank` 且调用时传 `rerank: true`。仅已授权片段可参与重排。服务端拒绝超出启动权限的请求。

配置 `agent.retrieval=smart` 后，在 `search_knowledge` 或 `get_context` 中传 `use_policy=true` 即可使用 Smart。服务未带 `--allow-hybrid` 启动时只在本地搜索。重排还需 `--allow-rerank`。执行 Smart 查询后响应中包含 `decision`。

v1.4.0 所有 MCP 工具的成功结果均声明对象输出。对 `list_spaces`、`list_knowledge` 和 `search_knowledge`，从 `structuredContent.items` 读取列表，空列表返回 `{"items":[]}`。搜索还提供 `mode`，可能附带 `warnings` 和 Smart 的 `decision`。原来直接读取 v1.3.0 数组的客户端需迁移。引用搜索命中前检查 `issues`、`conflicts` 和 `superseded_by`。`get_context` 从可引用正文中排除非当前文档，`excluded` 按原因统计整个筛选范围。

SDK 可调用 `Client.Hybrid` 或使用以下上下文选项。

```go
brief, err := client.BuildContext(ctx, dk.ContextOptions{
    Task: "SQLite", Files: []string{"store.go"}, Tokens: 400,
    Hybrid: true, Rerank: false,
})
```

## 按需复核记忆

切换分支后先检查 `validity` 和 `applicability`。不要仅因 HEAD 改变就重写笔记。先查找当前版本已有的结论。跨提交复核时提交已核实的 `commit` 和 `files`。若正文变化，按回执中的新 ID 和 revision 核验独立笔记，任务结束检查仍用原 `review_id`。

正文和关联文件不变且旧基准仍有效时，确认新提交会沿用原 ID，并保留先前的基准。匹配到先前基准时，`matched_commit` 给出实际采用的提交。若两个适用版本的明确事实互相矛盾，`issues` 仍会报告 `conflict` 并阻止引用。

1. `reference_candidates` 仅作历史线索。本地检索可返回到期、代码或同步来源变化、Git 证据暂时不可用的笔记。冲突、已被替代、跟踪来源缺失、路径非法或管理数据损坏的笔记仍会排除。传 `current_only=true` 关闭历史参考。
2. 主动核对直接相关的线索，用原空间和 ID 调用 `get_knowledge`（固定连接只传 ID），确认返回的版本与候选一致。检查最新代码、测试或源文件。无法确认时保持原样。
3. 对未脱敏的 Agent 笔记，调用 `propose_update`，传线索的 `review_id`、原空间、ID、当前版本、完整 `content`、非空的 `verification_reason` 和未来的 UTC 日期 `review_after`（YYYY-MM-DD）。结论仍成立时保留正文，部分变化时修正正文。代码变化后同步更新 `commit` 和 `files`，省略时保留原值。同步来源变化需先处理同步。用户笔记可由用户运行 `dk verify` 复核。
4. 修订沿用审核策略，待审期间保留已发布版本，冲突时重读。发布后重新获取上下文并用 `get_knowledge(id, revision, source)` 校验新引用。仅凭发布成功无法确认有效性。
5. `verify_evidence` 线索核实受阻时，用 `defer_recheck` 记录一次。传 `review_id`、统一入口的原 `space` 和一个 `reason`，可选 `insufficient_evidence`、`repository_unavailable`、`source_unavailable`、`tests_unavailable`、`inconclusive`。用户要求不保存时跳过写入。`manual_only`、`read_only` 和 `sync_source` 均跳过自动写入。
6. 任务结束前调用 `check_task_reviews`，仅传本次直接相关的 1–32 个 `review_ids`，没有则跳过。每条连接保留最近 256 个标识。优先处理 `needs_review`。`unresolved` 还包括暂缓、待审、版本变化和不可用项。版本变化时重读，待审时勿重复提交。说明影响结论的缺口，继续完成主任务。该只读检查由客户端发起，不能代替引用核验。

## Agent 检索偏好

配置 Agent 检索偏好只影响查询方式。自动保存的价值判断单独执行，笔记的价值等级不会改变召回顺序。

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

MCP 的 `propose_knowledge` 省略 `owner` 时默认归 `agent`。用户明确要求保存时，客户端须传 `owner=user`。修订保留原归属。下例为用户要求保存到固定项目的情况。统一入口还须传入准确的 `space`，自动选择项目时一并核验绑定。

```json
{"name":"propose_knowledge","arguments":{"owner":"user","task":"T42","type":"solution","tags":["sqlite"],"files":["store.go"],"content":"# SQLite\nKeep network calls outside write transactions."}}
```

## Agent 接入验收

`get_context`、`search_knowledge` 可同时按 `task`、`commit`、`type` 和 `tags` 筛选。标签需全部匹配。上下文优先置顶笔记，同组中优先覆盖更多关联文件的笔记，指定任务时同分优先最近更新。置顶笔记也受筛选约束。重试时保持任务 ID 和 Markdown 正文一致，提交时写明证据、相关文件及适用的复核日期，按回执判断是否需要人工审核。

```sh
make build
python3 scripts/agent-check.py
python3 scripts/agent-check.py --clients codex claude
go test ./examples/devflow -run TestTaskMemory -count=1 -v
```

第一条 Python 命令在临时库通过标准 MCP stdio 验证工具清单、跨进程读写、只读权限和空间隔离。它还会创建合成草稿、重试提交、模拟人工审核并核对引用与版本。可选的 `--clients` 检查通过指定客户端自己的命令在临时用户目录注册服务，要求对应程序在 PATH 中。可单独指定 `codex` 或 `claude`，不发起模型对话。

实际对话验收时，选一个临时项目，只允许客户端接收合成内容。请客户端为 T42 提交一条合成笔记。若待审，用 `dk review -space web` 查看并人工处理。若已发布，核对 ID 和版本即可。开启新会话，请客户端取回结论并列出 ID 与版本，再确认按 T43 查询不会返回该笔记。将 web 替换为实际选择的测试空间。

- 看不到工具时，确认 dk 绝对路径，重启客户端并运行 `codex mcp get dayknow` 或 `claude mcp get dayknow`。
- 只有只读工具时，检查是否使用默认统一知识中心或单个已有命名空间，并确认未启用 `--read-only`。
- 结果为空时，核对两端 `--home`、`dk ls -space web --task T42 --owner all`、标签和时效，不自动扩大范围。
- 引用冲突时重新取上下文，核实版本后再引用。

## 审核回执

写入时读取库级 `review.mode`。未设置时使用 `smart`。`auto` 允许直接发布。只有 `status=published` 表示当前版本已生效。`review_required=true` 时报告 `review_reason`、空间和 ID，请用户处理。Agent 不得自行更改策略或审批。来源、审核状态由存储层确定，MCP 不开放策略修改、审批、回滚、删除或授权。
