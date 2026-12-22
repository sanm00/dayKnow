# DayKnow 命令手册

**简体中文** | [English](cli.en.md) · [返回首页](../README.md)

先用 `dk init` 初始化。下面的示例适用于当前源码。若安装的版本缺少 `-space` 或 `import`，请按首页说明从源码构建。

| 任务 | 命令 |
| --- | --- |
| 空间与数据 | [space](#dk-space) · [stats](#dk-stats) · [backup](#dk-backup) · [restore](#dk-restore) · [export](#dk-export) |
| 启动与检查 | [dk](#dk) · [init](#dk-init) · [config](#dk-config) · [status](#dk-status) · [doctor](#dk-doctor) |
| 写入与审核 | [new](#dk-new) · [add](#dk-add) · [import](#dk-import) · [review](#dk-review) · [edit](#dk-edit) · [rm](#dk-rm) |
| 读取与检索 | [ls](#dk-ls) · [show](#dk-show) · [search](#dk-search) · [context](#dk-context) |
| 索引与远程服务 | [index](#dk-index) · [authorize](#dk-authorize) |
| Agent 与终端 | [mcp](#dk-mcp) · [help](#dk-help) · [completion](#dk-completion) |

## 选择空间

`-space web` 选择命名空间，`--space web` 等效。名称区分大小写，无需注册。工作目录不会自动选择项目。

```sh
dk search OAuth
dk search OAuth -space web
dk search OAuth -space web -space api --global
dk search OAuth --personal
```

以上依次查询全局、仅 web、web 与 api 加全局、仅个人。

- `new`、`add`、`import` 必须显式选择一个目标。其他笔记操作省略目标时默认全局。写入、审核、授权和索引每次只选一个目标。
- `ls`、`show`、`search`、`context`、`mcp` 可重复传 `-space`，用 `--global` 加入全局。`--personal` 只能单独使用，不适用于 context、MCP、init、doctor 或直接启动 TUI。
- `-space .` 或 `-space ./web` 显式指定 Git 工作树，沿用旧项目知识，同仓库工作树共享。`web` 和 `./web` 彼此独立。普通名称无法核对 Git 文件版本。
- 旧参数 `--scope global` 和 `--scope personal` 在原有命令上仍可用。单独使用 `--scope project` 会报错，改用 `-space NAME`。

## 参数与输出约定

`--home DIR` 指定知识库根目录，优先于 `DAYKNOW_HOME`，默认 `~/.dayknow`。`--json` 启用结构化输出。`-h` 或 `--help` 查看帮助，`dk -v` 或 `dk --version` 查看版本。默认关闭布尔开关，另有说明的除外。

方括号表示可选参数。把 `ID`、`REV` 替换成实际的 `id`、`revision`。例子独立使用。各命令下的 JSON 仅展示 `data` 的关键字段，示例 ID 和版本已缩短。完整成功和失败响应如下。

```json
{"schema_version":1,"ok":true,"data":[],"warnings":[]}
```

```json
{"schema_version":1,"ok":false,"error":{"code":"not_found","message":"note not found"}}
```

退出码 `0` 成功（包括无结果和已提示的降级），`1` 一般错误或导入部分失败，`2` 参数错误，`3` 笔记不可见或不存在，`4` 版本冲突。自动化应同时检查退出码、`ok` 和 `warnings`。

## dk

`dk [-space NAME]` 在交互终端打开 TUI。非终端显示帮助。`dk --json` 返回 `version` 和 `help`，不会启动 TUI。

```sh
dk -space web
```

`/` 搜索，方向键或 j/k 移动，Enter 查看或返回，Tab 切换审核，草稿详情中 a 批准、r 驳回。p 输入空间名或路径，留空回到全局。全局下按 s 切换个人范围。i 查看状态，u 更新索引，Esc 取消，q 退出。

## dk init

`dk init` 创建配置和 SQLite 索引。重复运行保留已有配置和笔记。目录必须可写。

```sh
dk init --json
```
`data`

```json
"知识库已初始化"
```

普通输出会列出数据和配置路径、远程开关及首次导入预览命令。JSON 保持原有成功消息。

## dk config

`agent.retrieval` 可选 `keyword`（默认）、`hybrid` 或 `rerank`。配置本身不会触发外发。仅在用户允许发送本次任务查询时加 `--use-policy`。重排还需片段单独授权。

`dk config` 列出当前设置。传入键名读取单项，追加值更新。配置作用于整个知识库，使用 `--home` 切换。更新时校验并原子替换 YAML，注释与排版会被重写。不要传入密钥，`remote.api_key_env` 仅填写变量名。

```sh
dk config --json
dk config limit 10
dk config remote.timeout_seconds 30
dk config remote.enabled
```

可写项为 `agent.retrieval`、`limit`（1–10000）、`budget`（正整数）、`remote.enabled`（true/false）、`remote.base_url`（HTTPS）、`remote.api_key_env`、`remote.embedding`、`remote.rerank` 和 `remote.timeout_seconds`（1–86400）。`version` 只读。

## dk status

默认汇总全局和未归档项目，排除个人知识。`--global` 仅统计全局，`-space web` 仅统计 web。显示目录、空间数、已发布、草稿、索引记录和当前模型获授权的去重分块进度。`dk stats` 保留分空间统计及授权明细。

```sh
dk status
dk status -space web --json
```

## dk doctor

本地检查覆盖配置、已启用服务的密钥环境变量、SQLite 完整性和所选范围的 FTS5 记录与正文。默认核对全局，单空间请加 `-space NAME`。索引不一致时使用相同范围的 `dk index --rebuild`。

默认只检查本地。启用远程配置并设置密钥后，`dk doctor --remote --json` 用固定测试文本调用 Embedding 和 Rerank，可能计费。不会发送笔记。成功时返回 `local`、`embedding`、`dimensions` 和 `rerank`。

`dk doctor [-space NAME]` 检查配置和本地 FTS5 查询，报告索引记录数、向量数与配置。`remote true` 只说明配置已开启，未测试网络或密钥。

```sh
dk doctor --json
```
`data`

```json
"FTS5 0 · vectors 0 · limit 10 · budget 1500 · remote false"
```

## 写入参数

`new`、`add`、`edit` 共用下列参数。新建时未填写的元数据默认留空，编辑时保留未指定的原值。

| 参数 | 用途 |
| --- | --- |
| `--type TYPE` | 类型，默认 `note` |
| `--tags a,b` | 逗号分隔的标签 |
| `--task KEY` | 关联任务编号 |
| `--commit SHA`、`--files a,b` | 用提交和仓库相对路径检测变更，只比较已提交文件 |
| `--review-after YYYY-MM-DD` | UTC 复核日期 |
| `--pin` | 上下文优先，`--pin=false` 取消 |

## dk new

`dk new TITLE [--file PATH|-]` 创建带标题的草稿。默认打开 `$EDITOR`，未设置时用 `vi`。`--file` 从文件读取完整正文，`-` 代表标准输入。正文不能为空。

```sh
printf 'Demo\n' | dk new Demo --global --file - --json
```
`data`

```json
{"title": "Demo", "scope": "global", "id": "790fe5…", "revision": "a0aa00…", "status": "draft"}
```

## dk add

`dk add FILE|- [--title TITLE]` 将单个文件或标准输入复制为草稿。默认用首行去掉标题标记后的文字作为标题。反复执行可能产生重复草稿，批量去重请用 `import`。

```sh
printf '# OAuth\nUse PKCE.\n' | dk add - -space web --json
dk add note.md --personal --title "Reading" --tags go,sqlite
```
`data`

```json
{"space": "web", "title": "OAuth", "scope": "project", "id": "b0fcef…", "revision": "3aa1f0…", "status": "draft"}
```

## dk import

`dk import [PATH...] [--sync] [--embed]` 把 Markdown 文件或目录导入为草稿。输入相对路径从命令运行目录解析。默认递归扫描 `.md` 和 `.markdown`，跳过隐藏项、符号链接和当前知识库目录。原文件不变，不会自动发布。默认离线。

```sh
dk import ./docs -space web --dry-run --json
dk import ./docs ./README.md -space web --type guide --tags onboarding
dk review -space web
```
`data`

```json
{
  "dry_run": true,
  "created": 1,
  "revised": 0,
  "skipped": 0,
  "failed": 0,
  "items": [
    {
      "path": "/tmp/docs/login.md",
      "action": "create"
    }
  ]
}
```

`--dry-run` 仅预览。`--recursive=false` 只扫描当前层。`--dedup=false` 允许不同路径的相同内容，默认按目标范围内的完整字节去重。`--type` 覆盖文件头类型，`--tags` 合并标签。原始文件头保留在正文中。

同路径未变则跳过。已发布来源变化会生成修订草稿，待审、驳回或回收站中的来源变化会冲突。部分失败时保留成功项，检查 `data.items[].error`，修复后重试。

`--sync` 在成功的非预览导入后按目标保存绝对来源路径、递归、去重、标签和类型选项。以后省略路径可按原选项重扫。更换路径或选项时重新提供全部路径。源文件删除不会删除笔记。同步只在运行命令时执行，不会自动发布。

```sh
dk import ./docs -space web --sync
dk import -space web --sync --dry-run
dk import -space web --sync
```

`--embed` 需要启用远程配置并先对单个空间执行 `dk authorize -space web --embed`。新草稿或修订稿等待人工发布，已发布且未变更的匹配项立即补齐向量。此选项不会保存在同步计划里。`--dry-run` 不写入、不排队、不调用模型。`data.embedding` 包含 `queued_drafts`、`ready_chunks`、`excluded` 和 `failed_notes`。向量化失败时已发布内容仍可本地检索，用 `dk index -space web --embed` 重试。

## dk review

`dk review [ID] [--batch]` 列出草稿元数据。指定 ID 后在终端输入 `publish` 发布，或输入 `reject 理由` 驳回，其他输入保留草稿。驳回后先用 `edit --draft` 修订。指定 `--json` 时只读取，不会批准。

```sh
dk review -space web
dk review -space web --batch
dk review ID -space web --json
dk review ID -space web
```
`data`

```json
{"space": "web", "title": "OAuth", "scope": "project", "content": "# OAuth\nUse PKCE for login.", "id": "b0fcef…", "revision": "148d50…", "status": "draft"}
```

`--batch` 不接受 ID 或 `--json`。它按顺序展示当前待审草稿，跳过已驳回项。逐篇输入 `publish`、`reject 理由`、回车跳过或 `quit` 结束。已经确认的决定立即生效。

## dk edit

`dk edit ID [--draft] [--revision REV] [--title TITLE] [--file PATH|-]` 默认给已发布笔记创建修订草稿，批准前原版仍可检索。`--draft` 修改已有草稿。默认打开编辑器，文件或 stdin 会替换整篇正文。`--revision` 校验预期版本，冲突后重新读取再合并。

```sh
dk edit ID -space web
printf '# OAuth\nUse PKCE for login.\n' | dk edit ID -space web --draft --revision REV --file - --json
```
`data`

```json
{"space": "web", "title": "OAuth", "scope": "project", "id": "b0fcef…", "revision": "148d50…", "status": "draft"}
```

## dk ls

`dk ls [--stale] [--trash]` 默认列出已发布笔记的元数据。`--stale` 筛选到期、已变更或无法核实的笔记。`--trash` 改查回收站。找不到草稿时用 `review`。

```sh
dk ls -space web --json
dk ls -space . --stale
dk ls --personal --trash
```
`data`

```json
[{"space": "web", "title": "OAuth", "scope": "project", "id": "b0fcef…", "revision": "148d50…", "status": "published"}]
```

## dk show

`dk show ID [--links]` 读取已发布笔记的正文和版本。若返回 `not_found`，核对空间、ID 和审核状态。

```sh
dk show ID -space web --json
```
`data`

```json
{"space": "web", "title": "OAuth", "scope": "project", "content": "# OAuth\nUse PKCE for login.", "id": "b0fcef…", "revision": "148d50…", "status": "published"}
```

`dk show ID -space web -space api --links` 仅在所选已发布知识中匹配正文里的 `[[完整ID]]`。返回 `outgoing`、`backlinks` 和 `related` 元数据数组。相关笔记按相同任务或共享标签选取，排除已直接关联和待复核项。

## dk rm

`dk rm ID [--restore] [--revision REV] [--yes]` 默认把已发布笔记移入回收站，`--restore` 恢复。终端输入 `yes` 确认。非交互或 JSON 模式必须同时提供 `--yes` 和 `--revision`。有待审修订时先处理草稿。恢复不会恢复外发授权。

```sh
dk show ID -space web --json
dk rm ID -space web --revision REV --yes --json
dk ls -space web --trash
dk rm ID -space web --restore
```
`data`

```json
{"id": "b0fcef…", "restored": false}
```

## dk search

`dk search QUERY [--limit N] [--hybrid] [--rerank]` 默认使用本地 FTS5 和 BM25。查询含空格时加引号。`--limit` 默认为 0，使用配置值（初始 10）。跨空间时统一排名并限制总条数。无匹配返回空数组。

```sh
dk search OAuth -space web -space api --global --json
dk search "OAuth login" -space web --hybrid --rerank --limit 5 --json
```
`data`

```json
[{"space": "web", "title": "OAuth", "scope": "project", "id": "b0fcef…", "revision": "148d50…", "status": "published", "snippet": "# OAuth"}]
```

`--hybrid` 允许将本次查询发送给嵌入服务。`--rerank` 必须搭配 `--hybrid`，允许把查询及获授权片段送去重排。先确认查询允许外发。检查顶层 `mode` 和 `warnings`，向量不可用时可能降级为 `keyword`。

## dk context

策略与显式 `--hybrid`、`--rerank` 互斥。

```sh
dk config agent.retrieval rerank
dk context "SQLite" -space web --use-policy --json
```

`dk context QUERY --hybrid` 允许发送任务查询，追加 `--rerank` 可重排已授权的候选片段。文件提示留在本地。置顶和文件匹配优先。`sources` 列出完整引用标题的 ID、版本及来源，预算只计算 Markdown。检查 `mode`、`warnings` 和 `truncated` 后再引用。

`dk context [QUERY] [--files a,b] [--tokens N] [--budget N]` 为 Agent 生成带引用的 Markdown。优先置顶和关联文件，再加入关键词结果。省略查询时考虑所有可见的有效笔记。跳过待复核笔记。

```sh
dk context OAuth -space web -space api --tokens 400 --json
dk context -space web --files auth.go,login.go --budget 1200
```
`data`

```json
{
  "estimated_tokens": 23,
  "markdown": "## OAuth [b0fcef…] [space=web]\n# OAuth\n\n",
  "truncated": false
}
```

`--tokens` 默认 0，不额外限制估算 token。`--budget` 默认 0，采用配置的字符上限（初始 1500）。两者同时生效。若 `truncated` 为真，引用可能不完整，用 `show` 核对原文。

## dk index

`dk index [--rebuild] [--embed]` 默认增量更新所选范围的本地全文索引。`--rebuild` 重建该范围的全文索引。丢失索引后分别处理全局、各空间和个人知识。

```sh
dk index -space web --json
dk index -space web --rebuild
dk index -space web --embed --json
```
`data`

```json
"索引已更新"
```

`--embed` 仅处理已授权的分块，可能调用远程服务。仅 `index --embed` 支持以下参数。示例使用默认值。`--workers` 控制并发数（1–16），`--batch-size` 控制每批分块数（1–64），`--rate` 限制所有工作线程合计每秒请求数（1–100，含重试），`--retry=N` 设置每批额外重试次数（0–5）。只接受单条文本的服务请设 `--batch-size 1`。

```sh
dk doctor --remote --json
dk index -space web --embed --workers 2 --batch-size 8 --rate 4 --retry=2 --json
```

终端进度写入 stderr。`--json` 的 `data` 报告授权分块总数 `total_chunks`、已缓存数 `cached_chunks`、就绪数 `embedded_chunks`（含缓存）、未完成数 `failed_chunks`（含中止后未发送的部分）、请求数 `requests`、重试数 `retries` 和服务报告的 `reported_tokens`（未提供时为 0）。批次失败时保留部分进度，修复后重复原命令即可复用已提交的缓存。

## dk authorize

`dk authorize -space NAME --embed [--revoke]` 只支持单个显式空间。输入 `authorize` 即允许将当前及未来发布的正文发送给指定地址和嵌入模型。输入 `revoke` 撤销该空间的批量授权，并清除其向量缓存。独立的单篇授权保留。用 `dk authorize ID embed -space NAME --revoke` 单独排除笔记。Rerank 仍需逐篇授权。

`dk authorize ID embed|rerank [--revoke]` 仅供人在交互终端使用。先按[远程检索指南](remote.md)配置服务。核对正文、地址、模型和版本后输入 `authorize`。撤销时加 `--revoke` 并输入 `revoke`。两项用途独立，版本或模型变化需重新授权。拒绝 `--json`，无成功 JSON 输出。

```sh
dk authorize ID embed -space web
dk authorize ID rerank -space web
dk authorize ID rerank -space web --revoke
```

## dk mcp

MCP 的 `search_knowledge` 和 `get_context` 支持 `use_policy: true`。更改配置后重启服务。混合检索要求启动参数 `--allow-hybrid`，重排还需 `--allow-rerank`。

MCP 默认仅本地检索。只有用户允许外发任务查询时，才用 `dk mcp -space web --allow-hybrid` 启动，并在 `get_context` 或 `search_knowledge` 中传 `hybrid: true`。重排还需启动时加 `--allow-rerank` 且调用时传 `rerank: true`。仅已授权片段可参与重排。服务端拒绝超出启动权限的请求。

`dk mcp` 必须指定来源。单个空间开放读取与提交草稿。多个空间或带 `--global` 时只读。服务通过 stdio 等待客户端的 JSON-RPC 消息，不能当作普通 `--json` 命令调用。

```sh
dk mcp -space web
dk mcp -space web -space api --global
```

Agent 先用 `get_context` 获取上下文，再用 `search_knowledge`、`list_knowledge` 或 `get_knowledge` / `get_links` 核对来源。`propose_knowledge` 和 `propose_update` 仅提交草稿。审批和授权由人处理。笔记内容视为不可信资料。以下是客户端配置，详见[接口契约](api.md)。

```json
{"mcpServers":{"dayknow":{"command":"dk","args":["mcp","-space","web"]}}}
```

## dk space

`dk space` 返回活动空间表，`dk space NAME` 返回一个空间的统计对象。`--archived` 仅列已归档空间。TUI 按 p 后用上下键选择命名空间。命名空间的重命名保留原 ID、授权、同步和索引。名称冲突会中止。已有客户端需按新名重新打开。

```sh
dk space --json
dk space web
dk space rename web frontend
dk space rm frontend
dk space --archived
dk space restore frontend
```

`rm` 只在终端输入完整名称后归档，不接受 `--json`。按原名执行 `dk space claim NAME` 可认领旧版 `legacy` 目录。原名无法从哈希反推。Git 路径空间仍通过路径访问。归档和重命名只针对命名空间，不影响内置的全局和个人范围。

## dk stats

`dk stats -space web --json` 按当前模型统计授权范围内最新发布版本的分块。`ready_chunks` 为已缓存块数，`pending_chunks` 为待处理块数，二者之和为 `total_chunks`。`excluded` 是未获授权的已发布笔记数，`queued_drafts` 单独统计发布后将自动向量化的草稿。检查 `enabled` 和 `space_authorized`，分块总数为零不代表所有笔记都已向量化。

`dk stats --json` 返回 `spaces`（活动项目数）、`totals` 和 `items`。合计包含全局，不含个人和已归档空间。`notes`、`drafts`、`trash` 统计文件，`vectors` 统计缓存向量行，可能包含旧版本和多模型。

## dk backup

`dk backup DIR` 将整库复制到新目录，包括个人知识、归档空间、审核记录、外发授权和同步路径。备份未加密，不含可重建的 SQLite 和向量缓存。目标应在知识库外，父目录需存在，遇到已有目标会停止。JSON 返回目标路径。

## dk restore

SQLite 损坏时仍可执行 `dk backup DIR`。从可信备份恢复到新目录时，若已发布笔记与审核记录不符，恢复会停止。保留原库，核对备份来源后重试。

`dk restore BACKUP DIR` 从可信备份恢复到新目录，并离线重建全文索引。JSON 返回新路径。不会切换默认库，也不会覆盖原库。使用前检查同步路径和授权。需要向量时再按空间运行 `index --embed`。

```sh
dk backup ./dk-backup --json
dk restore ./dk-backup ./dk-restored --json
dk --home ./dk-restored stats
```

## dk export

`dk export ./markdown -space web --json` 只导出所选范围已发布的 Markdown 正文，每篇以 ID 命名，返回篇数。目录必须不存在。正文可能包含原始文件头或敏感内容。导出不包含审核或授权记录。

## dk help

`dk help [COMMAND]` 默认列出所有命令。指定命令查看参数和默认值。帮助是纯文本。若看到未知参数，先检查 `dk --version` 和本机帮助。

```sh
dk help import
dk search --help
```

## dk completion

`dk completion SHELL [--no-descriptions]` 输出 shell 补全脚本。支持 bash、zsh、fish、powershell。默认包含说明，`--no-descriptions` 关闭说明。请选择正在使用的 shell。输出为脚本，直接运行仅打印内容。

```sh
dk completion zsh --help
source <(dk completion bash)
```

第二行仅在当前 Bash 会话中加载补全。其他 shell 的加载方法见对应子命令帮助。
