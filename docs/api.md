# DayKnow 集成契约

**简体中文** | [English](api.en.md)

## Go

`Proposal.Owner` 支持 `user`（默认）或 `agent`。修订保留原归属。`NoteFilter.Owner` 支持 `user`、`agent`、`all`。归属未确认的旧记录返回 `unknown`。传入 `Citation.Owner` 时一并核验。项目写入用 `Hub.SuggestedSpace` 解析本机绑定键，再用 `Hub.CheckedView(ctx, space, revision, key)` 在提交时重新核对绑定。

MCP 与 SDK 的笔记读取和提交回执默认脱敏。看到 `redacted=true` 表示命中的值已被 `[EMAIL]` 等占位符替换。请勿把展示内容当成完整原文提交。Agent 整篇修订已脱敏的笔记会返回 `ErrRedacted`，需由用户本地编辑。引用仍使用原 ID 和修订。[脱敏规则](remote.md#自动脱敏)。

空间名命中规则时，统一入口和固定连接均返回稳定别名。统一入口请照抄 `list_spaces` 的 `space`，核验引用时原样传回 `source`。本地 CLI 和固定连接启动参数仍用原名。别名不授予权限。重命名、归档或恢复前重新获取当前选择值与修订。Agent 无法用占位符或被隐藏的原值筛选任务和标签。

将 `github.com/sanm00/dayKnow` 导入为 `dk`。Go 模块路径区分大小写。目标版本发布 Git 标签前可用本地 Go workspace。[DevFlow 示例](../examples/devflow/context.go)会随测试编译。

```go
opts := dk.Options{Home: libraryDirectory, Spaces: []string{"web"}}
if err := dk.Init(ctx, opts); err != nil { return err }
client, err := dk.Open(ctx, opts)
if err != nil { return err }
defer client.Close()
draft, err := client.Propose(ctx, dk.Proposal{
    Scope: "project", Type: "decision", Title: "SQLite",
    Content: "Keep transactions short.", Tags: []string{"db"},
})
if err != nil { return err }
fmt.Println(draft.ID, draft.Status, draft.ReviewRequired, draft.NextAction)
```

调用方传入 context 并处理错误。Home 留空时使用 ~/.dayknow。CLI 使用自定义目录时需在 SDK 中显式设置同一 Home。`Spaces` 显式选择空间。`dk.Options{Spaces: []string{"web", "api"}, IncludeDefault: true}` 可只读检索两个空间和默认库。留空仅读默认库。旧版 `WorkDir` 可显式绑定 Git 路径，与 Spaces 互斥。

| 方法 | 行为 |
| --- | --- |
| List(ctx) | 返回所选范围内已发布的笔记，包含正文 |
| Get(ctx, id) | 读取单篇可见且已批准的笔记版本 |
| Search(ctx, SearchOptions) | 使用 Query、Scope、Limit 本地检索，返回元数据和片段 |
| Smart(ctx, SearchOptions, SmartPolicy) | 零值策略仅本地检索。用 Results.Mode 和 Results.Decision 核对实际模式和请求次数。 |
| Hybrid(ctx, SearchOptions, rerank) | 允许远程处理本次查询，检查 Mode、Items 和 Warnings |
| BuildContext(ctx, ContextOptions) | 使用任务关键词 Task、关联路径 Files、码点预算 Budget 和估算上限 Tokens |
| Propose(ctx, Proposal) | 按库策略提交笔记 |
| ProposeUpdate(ctx, id, revision, proposal) | 提交完整替换内容。以原笔记的 Proposal 为基础编辑可保留元数据 |
| Import(ctx, paths, opts) | 按库策略批量导入本地 Markdown。即使 err 为 nil 也要检查 ImportReport.Failed |
| Close() | 释放数据库连接 |

使用 errors.Is 判断 ErrInvalid、ErrNotFound 和 ErrConflict。发生冲突时重新读取，不要自动替换版本号后静默重试。SDK 不开放审批、外发授权或删除接口。

### 使用 Go SDK 批量导入

输入相对路径按调用进程的工作目录解析，Spaces 选择目标空间。ImportOptions 默认递归并去重，可通过 Shallow 或 AllowDuplicates 改变默认行为。检查计划后去掉 DryRun。SDK 禁止导入个人范围。MCP 不开放文件系统导入。

#### 检查导入结果

即使 `err` 为 nil，SDK 也会在 `ImportReport.Failed` 中统计导入失败的文件数。逐项查看 `report.Items` 的路径与错误。正式导入后，可从每个成功写入的回执区分已发布笔记和待审草稿。

```go
report, err := client.Import(ctx, []string{"./docs", "./README.md"}, dk.ImportOptions{
    Scope: "project", Tags: []string{"guide"}, DryRun: true,
})
if err != nil { return err }
if report.Failed > 0 {
    for _, item := range report.Items {
        if item.Error != "" { log.Printf("%s: %s", item.Path, item.Error) }
    }
    return fmt.Errorf("%d import errors", report.Failed)
}
```

`Client.Links(ctx, id)` 返回选定范围的引用、反向链接和相关推荐。`ImportOptions{Sync:true}` 可保存来源，传 nil 路径重扫。`SpaceReferences` 示例演示 DevFlow 在指定空间中构建任务上下文。

`ImportOptions{Embed:true}` 仅适用于已有空间授权的显式项目。已发布的匹配项可能产生远程请求，草稿在人工发布后处理。检查 `report.Embedding` 非空时的 `Failed`。此选项不随同步保存。

## CLI 与 JSON

`dk search` 默认读取 `search.mode`。Smart 模式下 `meta.requested_mode` 为 `smart`，`mode` 记录实际模式，`meta.decision` 说明选择原因。离线脚本请加 `--keyword`。

`dk stats --usage --json` 的 `data` 以接口路径为键。`token_status` 字段含义和用量统计限制见[命令手册](cli.md#dk-stats)。

`dk search OAuth -space web -space api --default` 合并检索两个项目与默认库。JSON v2 中 `scope: global` 仍是物理默认库标识。SDK 可用 `AllSpaces: true` 选择全部活动命名空间与默认库，`IncludePersonal: true` 显式加入私人知识。

通过 `dk COMMAND --help` 查看参数。自动化调用使用 `--json`，将 ID 视为不透明字符串。显式使用 `--keyword` 搜索成功但无匹配时返回如下结构。

```json
{"schema_version":2,"ok":true,"mode":"keyword","data":[],"warnings":[],"meta":{"query":"SQLite","requested_mode":"keyword","degraded":false,"returned":0,"suggestion":""}}
```

search 返回数组，show 和 review ID 返回单篇笔记，review 和 ls 返回元数据数组。混合搜索另含 mode。context 返回 markdown、estimated_tokens 和 truncated。估算时每四个 ASCII 字母、数字或空白计一个单位，其他码点各计一个单位。截断可能发生在引用或文档中间。默认字符上限同时生效。置顶和关联文件的笔记优先，其后是关键词结果。任务会作为搜索表达式处理，请使用简短关键词，引用前用 show 核对最新版。

```json
{"schema_version":2,"ok":false,"error":{"code":"conflict","message":"revision conflict"}}
```

退出码 0 表示成功，包括已说明的降级。1 表示一般错误，2 表示输入非法，3 表示找不到可见笔记，4 表示冲突。帮助、版本、交互界面和 MCP 分别使用自己的输出约定。空搜索结果也属成功。CLI 使用 JSON v2，脚本需同步升级。

### Markdown 与恢复

YAML 文件头保存 id、title、type 和可选的 tags、task、commit、files、review_after、recheck_reason、recheck_result、pinned、updated_at、base_revision、rejection、origin、review_mode、review_reason。归属取自父目录。revision 为原始文件字节的 SHA-256。导入的文件整体作为正文，原有文件头不能授予权限。approvals 中的审核记录绑定获批版本。

驳回时保留理由，可修改后重新提交。发布修订默认归档上一版本，可用 `dk history ID` 核对。归档保留笔记和审核记录，撤销远程授权。只有交互式 CLI 可以永久删除已归档文档。磁盘出错后重建索引。摘要不符的笔记不参与搜索。请恢复可信备份或导入新草稿，避免手改审核记录。

## MCP

自动新增时，`Client.Propose` 和 `Client.ProposeTask` 使用 `Owner: "agent"` 并提供 `Proposal.ValueAssessment`。可以先调用 `ValueAssessment.Evaluate()` 本地预判。`Status == "skipped"` 时读取 `SkipReason`，没有新 ID。详见[自动保存的价值判断](agents.md#自动保存的价值判断)。

`dk mcp` 提供七个查询工具、三个知识写入工具和四个空间管理工具。见[启动权限表](cli.md#dk-mcp)。`list_spaces` 返回当前空间选择值，知识提交必填 `space`。只读模式隐藏所有变更工具。SDK 使用 `dk.OpenHub(ctx, home)`，每次调用 `hub.Spaces(ctx)` 或 `hub.View(ctx, space)` 刷新选择。空字符串获取合并只读视图。指定 `default` 时新增使用 `Scope: "global"`，命名空间使用 `Scope: "project"`。通过 `hub.ArchivedSpaces(ctx)` 查询恢复目标。`hub.ChangeSpace(ctx, action, space, revision, newName)` 支持 `create`、`rename`、`archive` 和 `restore`。创建时传新名称和空版本，其他操作照抄列表的空间选择值和空间版本。仅改名时传非空 newName。视图共用连接，结束时关闭 Hub。

先初始化知识库。普通模式下指定一个已有命名空间时允许提交笔记。多个空间或带 `--global` 时只提供六个读取工具，包括 `check_task_reviews`。

```json
{"mcpServers":{"dayknow":{"command":"dk","args":["mcp","-space","web"]}}}
```

SDK 用 `ContextResult.ReferenceCandidates` 单列历史参考。可用 `ContextOptions.Filter.CurrentOnly` 或 MCP `current_only` 关闭。`evidence_state` 报告 Git 检查结果（`none`、`verified`、`changed`、`unavailable`），`evidence_reason` 给出原因。即使 `freshness` 为 `due` 也要检查全部 `issues`。核验 Agent 笔记后调用 `Client.ProposeRecheck(ctx, id, revision, content, dk.Recheck{Reason: evidence, ReviewAfter: date})`。可选的 `Commit` 和 `Files` 更新证据基准。见[复核流程](agents.md#按需复核记忆)。

`verification_source` 区分 Agent 提交的复核（`agent`）和本地验证记录（`local`）。复核来源不能证明经过人工审批。对相关线索保留 `target := candidate.ReviewTarget()`。提交成功后设置 `target.SubmittedID, target.SubmittedRevision = receipt.ID, receipt.Revision`。无法核实时可在原可写空间调用 `Client.DeferRecheck(ctx, target, reason)`。任务结束时用 `Client.CheckReview(ctx, target)` 检查，只有与提交回执版本完全匹配才会报告本次复核待审或发布。

工具包括 get_context(query?, current_only?, tokens?, budget?, files?, use_policy?, hybrid?, rerank?)、list_knowledge()、search_knowledge(query, limit?, use_policy?, hybrid?, rerank?)、get_knowledge(id)、get_links(id)、propose_knowledge(content, owner?, value_assessment?) 和 propose_update(id, revision, content, verification_reason?, review_after?, commit?, files?)。写入仅限选定的单个项目，由本地策略决定发布或送审。服务使用标准输入输出，不监听网络端口，也不允许任意读取文件。待审项请在本地终端审核。客户端负责控制工具结果的对外转发。

### 空间管理

以下工具仅完整统一知识中心可用。内置指引允许 Agent 在项目归属明确、查过活动和归档列表后创建缺失的空间。归属不清先询问。重命名、归档和恢复仅在用户明确要求时执行。服务端校验权限范围、名称、状态和版本。需要强制人工确认时请在客户端设置工具审批。

| 工具 | 调用参数 |
| --- | --- |
| `create_space` | `{"name":"web"}` |
| `rename_space` | `{"space":"web","revision":"…","new_name":"site"}` |
| `archive_space` | `{"space":"site","revision":"…"}` |
| `restore_space` | `{"space":"site","revision":"…"}` |

用 `list_spaces` 查看活动空间，恢复时用 `list_spaces({"archived":true})`。从 `manageable=true` 的目标行复制最新空间版本，每次变更或冲突后重新查询。空间版本与笔记版本独立。默认库可提交知识，不能改名或归档。新名称禁止路径、保留字 `default`、`global`、`personal` 和前缀 `space=`。归档只隐藏内容，恢复后保留原标识、知识与已有授权。

知识库目录下的 `space-audit.jsonl` 记录统一知识中心的空间变更时间、操作、目标、版本和结果，不含笔记正文。只有 `pending` 记录时先核对空间状态再决定是否重试。首次审计记录写入失败时，空间目录不会变更。

## Go SDK 批量向量化

在显式选择单个空间的客户端上调用 `client.EmbeddingProgress(ctx)` 查看统计。`client.Embed` 复用现有授权。两者均不授予权限，MCP 不暴露这两个方法。

```go
result, err := client.Embed(ctx, dk.EmbedOptions{
    Workers: 2, BatchSize: 8, Rate: 4, Retries: 2,
    Progress: func(p dk.EmbedReport) { log.Printf("%d/%d", p.Ready, p.Total) },
})
if err != nil {
    log.Printf("ready=%d remaining=%d error=%v", result.Ready, result.Failed, err)
}
```

终端进度写入 stderr。`--json` 的 `data` 报告授权分块总数 `total_chunks`、已缓存数 `cached_chunks`、就绪数 `embedded_chunks`（含缓存）、未完成数 `failed_chunks`（含中止后未发送的部分）、请求数 `requests`、重试数 `retries` 和服务报告的 `reported_tokens`（未提供时为 0）。批次失败时保留部分进度，修复后重复原命令即可复用已提交的缓存。

## 按需混合检索

`dk context QUERY --hybrid` 允许发送任务查询，追加 `--rerank` 可重排已授权的候选片段。文件提示留在本地。置顶和文件匹配优先。`sources` 列出完整引用标题的 ID、版本及来源，预算只计算 Markdown。检查 `mode`、`warnings` 和 `truncated` 后再引用。

MCP 默认仅本地检索。只有用户允许外发任务查询时，才用 `dk mcp -space web --allow-hybrid` 启动，并在 `get_context` 或 `search_knowledge` 中传 `hybrid: true`。重排还需启动时加 `--allow-rerank` 且调用时传 `rerank: true`。仅已授权片段可参与重排。服务端拒绝超出启动权限的请求。

v1.4.0 所有 MCP 工具的成功结果均声明对象输出。对 `list_spaces`、`list_knowledge` 和 `search_knowledge`，从 `structuredContent.items` 读取列表，空列表返回 `{"items":[]}`。搜索还提供 `mode`，可能附带 `warnings` 和 Smart 的 `decision`。原来直接读取 v1.3.0 数组的客户端需迁移。引用搜索命中前检查 `issues`、`conflicts` 和 `superseded_by`。`get_context` 从可引用正文中排除非当前文档，`excluded` 按原因统计整个筛选范围。

SDK 可调用 `Client.Hybrid` 或使用以下上下文选项。

```go
brief, err := client.BuildContext(ctx, dk.ContextOptions{
    Task: "SQLite", Files: []string{"store.go"}, Tokens: 400,
    Hybrid: true, Rerank: false,
})
```

## Agent 检索偏好

Smart 在本地回答问题时，若首条摘录提到了 API，可能在结果末尾补充同一笔记、同一版本中其他章节的调用示例。仅在结果条数有余量时补充一条，JSON 用 `example_for` 标明对应的 API。静默输出和上下文引用只列一次该笔记。

`Client.Smart(ctx, options, dk.SmartPolicy{})` 仅在本地检索。获准发送查询时才设置 `AllowHybrid`，允许重排已授权片段时再设置 `AllowRerank`。向 `ContextOptions.Smart` 传入策略指针可限制上下文检索。`Results.Decision` 记录本次请求次数。

`agent.retrieval` 默认使用 `smart`，也可固定为 `keyword`、`hybrid` 或 `rerank`。配置本身不会触发外发。仅在用户允许发送本次任务查询时加 `--use-policy`。重排还需片段单独授权。

```sh
dk config agent.retrieval smart
dk context "SQLite" -space web --use-policy --json
```

策略与显式 `--hybrid`、`--rerank` 互斥。 MCP 的 `search_knowledge` 和 `get_context` 支持 `use_policy: true`。更改配置后重启服务。混合检索要求启动参数 `--allow-hybrid`，重排还需 `--allow-rerank`。

Go SDK 通过 `Client.AgentRetrieval()` 读取偏好，用 `Client.AgentModes()` 查看可能用到的远程能力，通过 `ContextOptions{Task: "SQLite", UsePolicy: true}` 在本次调用使用。

## DevFlow 任务授权

示例适配器读取当前配置，按调用方传入的任务授权上限检查，固定模式超出授权时返回 `dk.ErrInvalid`，Smart 只在授权范围内选择。下例只允许混合检索。

```go
brief, err := devflow.PolicyReferences(ctx, home, []string{"web", "api"}, "SQLite", nil, true, false)
```

```sh
go test ./examples/devflow -run TestPolicyReferences
```

## 引用核验

MCP 的 `get_context` 和 `search_knowledge` 支持按 `task` 任务 ID、`commit` 提交前缀筛选，`limit` 取 1–10000。筛选先于检索。将引用中的 `id`、`revision` 和 `source` 传给 `get_knowledge`，遇到冲突重新获取上下文。SDK 对应 `Client.LocalSearch`、`ContextOptions.Filter` 和 `Client.VerifyCitation`。后续会话只能检索已发布版本。

```json
{"name":"get_context","arguments":{"task":"T42","limit":3,"tokens":600}}
```

MCP 的 `propose_knowledge` 省略 `owner` 时默认归 `agent`。用户明确要求保存时，客户端须传 `owner=user`。修订保留原归属。下例为用户要求保存到固定项目的情况。统一入口还须传入准确的 `space`，自动选择项目时一并核验绑定。

```json
{"name":"propose_knowledge","arguments":{"owner":"user","task":"T42","type":"solution","tags":["sqlite"],"files":["store.go"],"content":"# SQLite\nKeep network calls outside write transactions."}}
```

## DevFlow 任务记忆

[SDK 适配示例](../examples/devflow/memory.go)跨指定空间读取已发布的任务引用，向选定的单个空间提交笔记。执行 `go test ./examples/devflow -run TestTaskMemory -v` 离线验证。

用 `FinishWithReviews` 在任务结束时检查选中的线索。目标和正文都留空时仅检查，单条检查失败返回 `unavailable`，不妨碍独立提交。

`TaskMemory.Start` 核验引用，`Finish` 使用 `Client.ProposeTask` 并要求非空任务 ID。重试时应发送同一项目和任务 ID、相同的元数据与完全一致的 Markdown 正文，以复用回执，并发重试也生效。MCP 的 `propose_knowledge` 带任务时同样处理。重试不修改原有元数据，已发布内容用 `Get` 读取。已驳回或过期的匹配项返回冲突。草稿仍需人工审核。

## Agent 接入验收

`get_context`、`search_knowledge` 可同时按 `task`、`commit`、`type` 和 `tags` 筛选。标签需全部匹配。上下文优先置顶笔记，同组中优先覆盖更多关联文件的笔记，指定任务时同分优先最近更新。置顶笔记也受筛选约束。重试时保持任务 ID 和 Markdown 正文一致，提交时写明证据、相关文件及适用的复核日期，按回执判断是否需要人工审核。

## 审核回执

写入时读取库级 `review.mode`。未设置时使用 `smart`。`auto` 允许直接发布。只有 `status=published` 表示当前版本已生效。`review_required=true` 时报告 `review_reason`、空间和 ID，请用户处理。Agent 不得自行更改策略或审批。来源、审核状态由存储层确定，MCP 不开放策略修改、审批、回滚、删除或授权。

提交回执的 `action` 区分 `created`、`updated` 和 `duplicate`。发布与向量化分别完成。已授权空间可在发布后自动生成向量，`Close()` 会等待进程内任务结束。
