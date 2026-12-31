# DayKnow CLI 命令手册 · 新版规范

[English](cli.en.md) · [README](../README.md)

本版包含破坏性更改。升级前检查脚本，将旧 `--global` 改为 `--default`，移除 `--scope`。原有 global 数据继续作为默认空间读取。

[dk](#dk) · [dk init](#dk-init) · [dk config](#dk-config) · [dk auth](#dk-auth) · [dk status](#dk-status) · [dk doctor](#dk-doctor) · [dk space](#dk-space) · [dk stats](#dk-stats) · [dk cache](#dk-cache) · [dk new](#dk-new) · [dk add](#dk-add) · [dk import](#dk-import) · [dk sync](#dk-sync) · [dk duplicates](#dk-duplicates) · [dk review](#dk-review) · [dk edit](#dk-edit) · [dk archive](#dk-archive) · [dk delete](#dk-delete) · [dk issue list](#dk-issue-list) · [dk supersede](#dk-supersede) · [dk verify](#dk-verify) · [dk ls](#dk-ls) · [dk show](#dk-show) · [dk search](#dk-search) · [dk context](#dk-context) · [dk index](#dk-index) · [dk authorize](#dk-authorize) · [dk export](#dk-export) · [dk backup](#dk-backup) · [dk restore](#dk-restore) · [dk mcp](#dk-mcp) · [dk help](#dk-help) · [dk completion](#dk-completion)

## 选择空间

`dk search --global` 不搜索归档空间。全局检索排除归档、未认领目录和仅通过路径指定的 Git 空间。用 `dk space --archived` 查看已归档空间。

| 搜索命令 | 实际范围 |
|---|---|
| `dk search SQLite` | 默认库和所有活动命名空间，不含私人库 |
| `dk search SQLite --global` | 搜索默认库和活动命名空间，排除归档、未认领目录和仅按 Git 路径访问的空间 |
| `dk search SQLite --default` | 仅默认库 |
| `dk search SQLite --personal` | 仅私人库 |
| `dk search SQLite -space web` | 仅 web |
| `dk search SQLite -space web -space api` | web 和 api |
| `dk search SQLite --default -space web` | 默认库和 web |
| `dk search SQLite --default --personal` | 默认库和私人库 |
| `dk search SQLite --global --personal` | 全局范围加私人库 |

普通浏览跨空间，写入单一空间。项目绑定用于选择新增目标，也用于匹配本地 Git 证据，不限制检索范围。`--space` 与 `-space` 等效，可重复，名称区分大小写，也可显式传 Git 路径。

```sh
dk ls
dk search "DayKnow" --default
dk search "SQLite" -space web -space api
dk search "SQLite" --default -space web --personal
dk search "SQLite" --global --personal
```

`--default` 仅默认库，`--personal` 仅私人库。`--global` 是默认库与所有活动命名空间的并集，排除归档、未认领目录和仅按 Git 路径访问的空间。它只可叠加 `--personal`。指定任意范围即替换隐式范围。写入拒绝全局及多目标。

默认全局：`dk`、`ls`（别名 `list`）、`context`、`search`、`show`、`review`、`stats`、`status`。`edit`, `archive`, `unarchive`, `delete`, `verify`, `supersede` 按唯一 ID 定位原空间。默认单库：`import`、`index`、`doctor`、`export`。v1.3.0 `mcp` 默认启动统一知识中心。个人知识必须显式选择。整库备份是例外。

## 通用参数与输出

临时切换知识库时，`--home DIR` 优先于 `DAYKNOW_HOME` 环境变量和默认路径 `~/.dayknow`。在独立库试用审核策略时，每条命令都要选择同一个库。

### 短 ID 冲突与终端输出

`-h/--help` 查看帮助，`-v/--version` 查看版本。`--json` 给自动化使用，保留完整 ID。短 ID 冲突时，可用 `dk ls --json` 获取完整 ID。终端可用唯一的 8 到 32 位十六进制前缀，冲突时补充字符。`--quiet` 精简列表和搜索输出并隐藏索引进度。`--verbose` 将命令和范围写到标准错误并解释搜索模式。两者互斥。`--no-color` 或 `NO_COLOR` 关闭终端样式。

### JSON 信封、错误字段与退出码

脚本先检查 `ok`。写入成功后读取 `data.action` 与 `data.status`。向量化进度需另查 `dk stats --vectors --json`，其中的失败分块不影响已发布状态。

JSON 信封包含 `schema_version`、`ok`、`data` 和 `warnings`，失败检查 `error.code`、`error.message`。退出码 0 成功（含空结果或已提示的降级），1 运行错误或部分失败，2 参数错误，3 不存在或不可见，4 版本冲突。MCP 使用 stdio 协议。

## dk

`dk [SPACE...]`

终端中打开 TUI，非交互显示帮助。80 列起并排显示结果和预览，窄屏上下排列，列表下只保留简短预览，Enter 进入全屏。切换空间、归属或页面后，焦点回到列表。加载期间按下的 ↑↓ 在新列表就绪时依次生效，预览跟随选中项。默认范围和归属与 `dk ls` 一致，包含归属未确认的旧记录。审核列表始终包含所选空间的所有归属。

| 操作 | 按键和行为 |
| --- | --- |
| 搜索与阅读 | `/` 本地实时搜索，支持中文粘贴、←→ 编辑、Ctrl+U 清空。↑↓ 或列表中的 j/k 选择，Enter 打开详情，PgUp/PgDn 翻页，Home/End 到首尾。Esc 取消输入、退出详情或清除已提交的搜索。草稿和归档按标题及正文子串匹配。 |
| 范围 | `p` 输入空间名筛选，↑↓ 预览该空间中符合当前筛选的文章标题，按 Enter 切换，也可输入 Git 路径。切换后保留检索词，Esc 取消。单键 `g` 全局、`d` 默认、`s` 私人。`o` 在我的、Agent、全部归属间切换。 |
| 新增与编辑 | `n` 预选项目绑定，未绑定时手动选择。确认页可用 `o` 切换新文档归属，默认归用户。Enter 启动 `$EDITOR`，未设置时使用 vi。首行作为标题，保存退出后按审核策略提交。空白或未修改则取消。`e` 编辑正文，保留原空间和归属。`h` 查看已发布文档的修订记录。已授权的项目发布后可能自动向量化。 |
| 审核 | Tab 切换草稿。Enter 查看审核原因、修订差异与向量化提示，`v` 切换完整修订稿。详情中按 `a` 输入 `publish` 批准，按 `r` 输入理由驳回。已驳回的草稿用 `e` 修订重提。 |
| 归档 | 知识列表按 `a` 输入 `yes` 归档。`A` 打开归档列表，`r` 输入 `yes` 恢复。选中归档文档，按 `Enter` 打开详情，按大写 `D` 核对删除影响。输入 `yes` 后按 `Enter` 永久删除，按 `Esc` 取消。删除不可撤销。 |
| 工具 | `?` 帮助，`:` 命令菜单，Ctrl+R 刷新，`t` 查看全库用量，`i` 诊断，`u` 更新当前范围索引，`q` 退出。 |

TUI 约每秒检查一次本地文件和目录的修改时间。其他 CLI 或 MCP 会话更新知识时，列表、预览和待审数量会自动刷新。搜索条件会保留，仍匹配的选中文档会保留阅读位置。编辑或确认期间暂停刷新，结束后恢复。按 Ctrl+R 可立即重载。

`SPACE` 表示一个实际目标，`SPACE...` 表示可组合读取的范围。

## dk init

`dk init [--home DIR]`

初始化 YAML、Markdown 目录和 SQLite。重复执行保留现有内容。

## dk config

`dk config [KEY [VALUE]]`

列出、读取或设置配置。只保存密钥变量名。

```sh
dk config limit 10
dk config budget 1500
dk config review.mode smart
dk config index.embedding.mode smart
dk config search.mode smart
dk config search.smart.auto_rerank true
dk config agent.retrieval smart
dk config agent.tokens 2000
dk config display.color auto
```

可选的远程配置。确认服务地址后再启用远程调用。

```sh
dk config remote.base_url https://api.moark.com/v1
dk config remote.api_key_env MOARK_API_KEY
dk config remote.embedding Qwen3-Embedding-4B
dk config remote.rerank Qwen3-Reranker-4B
dk config remote.timeout_seconds 30
dk config remote.enabled true
```

以下是[推荐示例](../examples/config.yaml)的部分设置。审核、搜索和 Agent 检索默认使用 `smart`，显式设置优先。`display.language` 控制搜索摘要提示（zh、en），其余交互提示仍为中文。颜色支持 auto、never。`search.mode` 决定 `dk search` 的默认模式，可选 keyword、vector、hybrid、rerank、auto、smart。兼容 `dk search --use-policy`。显式模式或 `--exact` 优先。

```yaml
index:
  embedding:
    mode: smart
    async: true
    retry: 3
review:
  mode: smart
search:
  mode: smart
  smart:
    confidence_threshold: 0.85
    minimum_similarity: 0.4
    auto_rerank: true
  typo: true
  highlight: true
  snippet_length: 240
  rerank_candidates: 20
display:
  language: zh
  color: auto
  short_id: true
  markdown: true
agent:
  retrieval: smart
  tokens: 2000
```

## dk auth

`dk auth login [--stdin]`、`dk auth status`、`dk auth logout` 均支持 `--home DIR` 和 `--json`。密钥按知识库管理，不能指定空间。使用与目标进程相同的 `DAYKNOW_HOME` 或 `--home`。

1. 先核对 `dk config remote.base_url` 和 `dk config remote.api_key_env`。
   运行 `dk auth login`，在隐藏输入提示下输入密钥。本库只保存一份凭据，再次保存会替换原值。自动化可用 `--stdin` 从密钥管理器管道读取一行可见 ASCII 字符，最多 8192 字节，不含空格。不要将密钥放入命令参数或 Shell 历史。
2. 运行 `dk auth status --json`，或在 TUI 按 `i` 查看来源和文件状态。非空环境变量优先，`source` 为 `environment`、`file` 或 `none`。文件只匹配原 HTTPS 地址（含路径，忽略末尾斜杠）和变量名。环境变量不受文件绑定限制，修改地址时也要检查进程环境。
3. `file_status` 为 `ready` 表示文件匹配，`missing` 表示缺失，`mismatch` 表示绑定变化。`unsafe` 或 `invalid` 时检查目录、权限、链接和文件格式。系统拒用异常文件，也不会覆盖或删除它。缺少可用密钥时仍可本地检索。
4. `dk auth logout` 删除本库文件，不清除环境变量，不撤销服务商密钥。文件轮换对后续远程请求生效。已启动进程若仍继承旧环境变量，请清除后重启。更换地址后请重启长期运行的客户端以载入新配置。

`auth.json` 是明文文件。库目录须归当前用户所有，且组及其他用户不可写。凭据文件须为当前用户所有的普通文件，权限 `0600`，不能使用符号链接或多个硬链接。DayKnow 的备份、恢复、笔记导出和同步不携带凭据。自行复制目录或使用第三方备份时请单独排除。MCP 没有凭据管理工具。保存密钥和查询状态都在本地完成，也不会修改外发授权。

## dk status

`dk status [--project] [--json]`

查看已发布、草稿、索引和向量进度。远程启用仅表示配置。

## dk doctor

`dk doctor [SPACE] [--remote]`

本地检查配置、密钥是否存在、SQLite 和全文索引。只有 `--remote` 发送固定测试文本，可能计费。

## dk space

`dk space [NAME | create NAME | rename OLD NEW | archive NAME | unarchive NAME | claim NAME | bind NAME | unbind | migrate common] [--archived]`

无参数列出活动空间。`--personal` 查看私人库。显式批量导入可登记空间。archive 归档，unarchive 恢复，claim 按原名认领旧目录。

在项目内运行 `dk space bind NAME` 绑定已有项目空间，`dk status --project --json` 检查匹配，`dk space unbind` 解除。Git worktree 共享绑定，嵌套仓库独立。非 Git 项目可绑定目录。绑定仅在本机有效，不随备份迁移。旧库先运行 `dk space migrate common --dry-run`，再运行 `dk space migrate common` 永久移除空的 common。存在数据、授权、同步计划或残留索引时停止。

如需跨目录核验 Git 证据，在已绑定的仓库运行 `dk space repo remember`。仓库路径仅保存在本机，不进入备份或 MCP 响应。在该仓库运行 `dk space repo forget` 可清除记录，保留绑定。优先使用当前已绑定的工作区。跨目录时重新核对仓库根目录、Git 身份和空间绑定。仓库缺失或匹配不唯一时保留未知状态。文件有变化时需核对受影响的结论。

`new`（别名 `create`）和 `add` 支持 `--owner user|agent`，默认用项目绑定。通用知识用 `-s default` 或 `--default`。缺少目标时需选择已有空间，非交互返回 `space_required`。`ls`、`search` 默认显示用户和归属未确认的记录，`context` 默认包含全部归属。显式筛选用 `--owner user|agent|all`。修订保留原归属。`--agent` 仅标记提交渠道。

## dk stats

`dk stats [SPACE...] [--tags | --types | --vectors]`

`--tags`、`--types` 按标签或类型统计已发布笔记，`--vectors` 汇总授权分块进度。`dk stats --usage` 单独运行，按接口显示全库累计请求、有效计数响应和已报告 token。包含私人请求和远程诊断，仅保存计数。0 和未报告分开统计。JSON 的 `token_status` 区分无请求 `no_requests`、无有效计数 `unknown`、接口报零 `reported_zero` 和已报告正用量 `reported`。即使总量字段为 0 也优先使用，不叠加输入量。报零不代表免费。计数从本版开始，保存在 index.sqlite，删除索引文件或从备份恢复会清零，不能作为账单。

## 写入参数

new、add、edit 支持 `--type TYPE`、`--tags a,b`、`--task ID`、`--commit HASH`、`--files a,b`、`--pin`、`--review-after YYYY-MM-DD`。按写入审核策略发布或保留草稿。自动化客户端使用 CLI 时加 `--agent` 标记来源，不可与 `--draft` 或私人空间合用。MCP 和 SDK 自动标记。

## dk cache

`dk cache clear`

`--auto` 在有已授权文档向量时允许外发查询做向量化。关键词与向量首选相同，或获得重排授权的候选少于两篇时跳过重排。其他情况下可发送查询和获准片段。通过 `mode` 与 `warnings` 检查降级。普通搜索遵循 `search.mode`。

`--cache` 需配合向量、混合、重排、Auto 或 Smart 模式显式启用。在 index.sqlite 中保存查询摘要哈希与向量，按端点、模型、维度和所选空间隔离。哈希和向量也应妥善保护。有效期 24 小时，使用时清理过期项，全库至多 1,024 条。每次检索重新检查授权。基线脚本的查询复用机制独立。

```sh
dk search "SQLite" -space web --auto --cache --explain
dk stats --cache
dk stats --usage --embed-price 1 --rerank-price 2
dk cache clear
```

`dk stats --cache` 汇总有效条目及上次清理后的命中率。`dk cache clear` 清除全库查询向量与命中计数，保留文档向量。`--usage` 显示自启用计时以来的接口平均耗时。示例价格为同币种每百万 token 的假设单价。按接口类型汇总全部模型已报告的正用量估算，null 表示未定价或未知，实际费用请核对账单。

## dk new

`dk new TITLE [--file FILE|-]`

新建笔记。省略文件使用 EDITOR 环境变量指定的编辑器，默认 vi。

## dk add

Agent 自动调用 `dk add` 或 `dk new` 时附加 `--agent --owner agent --value-assessment "$ASSESSMENT_JSON"`。变量内容取自[自动保存的价值判断](agents.md#自动保存的价值判断)中 `value_assessment` 内层的 JSON 对象。`skipped` 表示未创建笔记或草稿。

`dk add FILE|- [--title TITLE]`

添加一篇 Markdown，短横线读取标准输入。

## dk import

`dk import [PATH...] [--recursive=false] [--dedup=false] [--sync] [--dry-run] [--embed] [--type TYPE] [--tags a,b]`

默认递归、去重。预览不写入。`--sync` 可保存并复用来源；`--embed` 只处理已授权内容。`--include`、`--exclude` 按文件名通配符筛选。

```sh
dk import README.md ./docs -space dayknow --dry-run
dk import README.md ./docs -space dayknow
dk review -space dayknow --batch
dk ls -space dayknow
dk search "DayKnow"
```

## dk sync

`dk sync [SPACE...] [--dry-run]`

每个目标空间保存一份同步计划，按需执行。变更按写入审核策略处理，源文件删除后保留原笔记。


```sh
dk import ./docs -space web --sync
dk sync -space web --dry-run
dk sync -space web
dk sync --global --dry-run
dk duplicates --global --json
```

省略范围只同步默认空间。`--global` 跳过无计划的空间，私人空间需显式加入。`missing` 表示上次成功扫描后消失的已跟踪文件，旧计划从下一次成功的非预览同步开始跟踪。根路径不可访问时报错。路径存于本地计划且出现在报告中。非预览同步中发布的新版本遵守自动向量化策略。审核后，同一模型和获授权笔记中未变的分块可复用向量，用 `dk index -space web --embed` 处理剩余分块。

## dk duplicates

`dk duplicates [SPACE...]`

在所选范围内按正文原始字节分组，默认检查全局已发布笔记。仅列出 ID、标题和来源，不合并或删除。

## 写入审核策略

`review.mode=smart` 下，普通提交在同一空间内查重。相同任务和元数据的正文即使换行格式、末尾换行或标签与文件顺序不同，也复用原回执。正文缩进和大小写保留。新建、修订和重复分别返回 `action=created`、`updated`、`duplicate`。仍以 `status` 判断是否已发布。

开启冲突检查与历史记录时，唯一同名、同来源、元数据一致、时效有效的低风险笔记可以自动追加。提交须保留原文并另起一行补充，有任务时须匹配任务 ID，无任务时须有相同的 Markdown 一级标题和原正文。新版本沿用 ID 并记录 `base_revision`。置顶、导入、人工审批过的笔记不做这种自动追加。不同结论、多项同名、追加内容中同一配置键出现不同值等情况转人工审核。规则无法识别所有语义冲突。需要改写原文时先读取当前版本，再按 ID 和版本提交修订。

`dk config review.mode` 和 `dk status` 显示当前策略。未设置时统一使用 `smart`。`dk config review.mode manual` 要求逐项审核，`dk config review.mode smart` 启用本地规则，`dk config review.mode auto` 自动发布所有有效写入。切换不补发既有草稿。审核与 `search.mode`、`agent.retrieval` 相互独立。

```yaml
review:
  mode: smart
  detect_sensitive: true
  detect_conflict: true
  required_tags: [review-required, critical]
  keep_history: true
```

- `smart` 检查新建、修订、导入和同步。`detect_sensitive` 控制命中敏感值是否送审。关闭后仍扫描和脱敏。`detect_conflict` 在同一空间比较忽略大小写、合并空白后的标题，正文不同则送审。此规则无法识别所有语义矛盾。
- `dk config review.required_tags '["review-required","critical"]'` 替换需审核的标签列表。标签忽略大小写和前导 `#`。受保护标签独立生效。驳回后重提、Agent 或导入过程修改人工维护及其他来源的版本也需审核。历史版本缺少来源时按人工维护处理。
- `auto` 包括敏感内容，只用于可信写入。任何模式下版本过期、已存在待审修订等写入冲突仍会报错。外发始终遵守授权及敏感保护。普通发布遵循独立的向量化策略。通过 `import --embed` 导入时，已获授权的自动发布内容可在本次发送。
- 终端显示审核结果和原因。JSON 提供 `status`、`review_mode`、`review_reason`、`review_required` 和 `next_action`。同内容及元数据的重复提交在 smart 和 auto 下复用回执。导入与同步看 `items` 中每条记录，预览、失败和缺失项没有发布回执。
- `--approve-all` 仅适用于 manual 模式创建且未修改的可信 CLI 导入草稿。smart 判定需要审核的项目必须逐篇处理。

## dk history

`dk history ID -space web` 列出当前版本和已保留的历史版本。`review.keep_history` 默认开启。设为 false 后停止保存新快照，旧快照保留。备份包含历史正文，注意保护备份。常规搜索和 MCP 不读取历史。

`dk history ID -s web --rechecks [--json]` 按时间倒序列出保留版本的已发布复核、当前版本最近一次人工验证和最近 16 次暂缓。暂缓记录在本地单独保存时间、版本、随机标识、结果和原因码，正文、复核日期和索引保持不变。

## dk rollback

`dk rollback ID OLD_REV --revision CURRENT_REV -space web` 将历史内容提交为新修订，按当前策略处理。两个版本号均从 `dk history` 复制完整值。版本不一致或已有待审修订时停止，回滚不会恢复历史外发授权。

## dk review

`dk review [ID] [--batch | --approve-all]`

列出草稿。指定 ID 或 --batch 时在终端输入 publish 发布、reject 理由 驳回、quit 退出，其他输入跳过。JSON 仅读。`--approve-all` 仅接受新版 CLI 导入且之后未编辑的草稿，仅限显式单空间内可信文件导入且人工确认，不批准 AI、冲突或已驳回草稿。

## dk edit

`dk edit ID [--file FILE|-] [--draft] [--title TITLE] [--revision REV]`

提交修订，发布前保留旧版本。--draft 修改草稿。

## dk archive

`dk archive ID` · `dk list --archived` · `dk show ID --archived` · `dk unarchive ID`

先处理待审修订。非交互归档和取消归档要求完整 ID 与版本，传入 `--yes --revision REV`。归档撤下索引并撤销外发授权。取消归档保留 ID 和历史，授权需重新授予。旧版已移除的文档可直接从归档列表找回。统计字段为 `archived_notes`。

## dk delete

`dk delete ID --dry-run [--json]` 预览已归档版本、历史数量和同空间引用数。执行 `dk delete ID` 后在终端重新输入完整 ID 确认。永久删除清理本库历史和派生数据，不改动其他文档、备份及外部源文件。来源仍在时，同步可能再次导入。清理中断后重新预览并确认。没有免确认参数、MCP 删除工具或永久删除空间命令。

## dk issue list

`dk issue list [-s SPACE] [--kind conflict|superseded|due|missing|source_changed|changed|unknown]`

Smart 将命中事实冲突的低风险投稿转待审（`fact_conflict`）。规则仅比较同空间、同环境中明确的重试次数、审核模式和简单数值、布尔值或模式配置，不能判断任意语义矛盾。已发布的冲突双方可搜索并显示警告，自动上下文跳过双方，包括置顶项。`excluded` 统计整个筛选范围，同一篇可有多项原因。已跟踪的来源变更或缺失由 `dk sync` 检查，预览不会改变有效性。

## dk supersede

`dk supersede OLD NEW [--revision REV --new-revision REV]` 让同空间已发布的 NEW 替代 OLD。替代关系跨修订保留。归档或删除 NEW 不会自动重新启用 OLD。撤销用 `dk supersede OLD --undo`。

## dk verify

`dk verify ID --review-after YYYY-MM-DD --reason TEXT [--revision REV]` 为当前修订记录本地复核依据和未来的 UTC 复核日期（`next_review`），不会改写原有 `review_after`。复核不能清除冲突、替代或来源变化。

## dk ls

用 `dk list -s web` 只列出 web 空间内的文档。`-s` 是 `--space` 的简写。

`dk ls [SPACE...] [--draft | --stale | --archived] [--limit N] [--offset N] [--full-id]`

默认列出已发布知识，空列表显示范围。支持 `--sort updated` 和 `--sort title`。

## dk show

用 `dk show ID --meta` 查看命中类型和位置，加 `--json` 获取 `data.sensitivity`。待审稿再加 `--draft`。每条记录的 `field` 对应原始字段，`start`、`end` 按 Unicode 码点从 0 计数，包含起点、不含终点。元数据也可能含敏感值，输出请留在本地。

`dk show ID [--raw | --links | --meta | --draft | --archived]`

阅读 Markdown、原文、关联知识、元数据或草稿。

## dk search

`--smart` 先做本地检索。证据不足或需要比较时，只有 `remote.enabled` 已开启且存在已授权向量，才可能发送原始查询做向量化。重排还需要至少两个单独获准的候选片段，关键词和向量首选相同时跳过。范围包含私人笔记、带双引号或反引号、识别为敏感的查询都只走本地。用 `--keyword` 可强制本地检索。

`search.smart.confidence_threshold` 设置跳过向量检索所需的本地评分，`minimum_similarity` 设置最低向量余弦相似度。两者范围均为 0 到 1。`search.smart.auto_rerank` 设为 false 即可跳过重排。用 `--explain` 或 JSON 中的 `meta.decision` 查看原因。

用 `--explain` 看到“请求 smart · 实际 keyword”表示 Smart 已生效，本次选择了本地检索。JSON 中的 `meta.decision.reason` 会说明原因，`protected_tag` 表示按保护标签筛选，`sensitive` 表示查询疑似敏感，`remote_disabled` 表示远程服务已关闭。

`dk search QUERY [SPACE...] [--cache] [--auto | --smart | --mode keyword|vector|hybrid|rerank|auto|smart | --use-policy] [--limit N]`

写入笔记时加 `--tags sensitive`，即使已授权也跳过远程向量化和重排，本地仍可搜索。检测到敏感查询时只在本地检索。获授权的文档会先替换检测到的敏感值，再生成远程请求。检测可能遗漏，保密查询请加 `--keyword`。

新库初始模式为本地关键词。快捷参数 `--keyword`、`--vector`、`--hybrid`、`--rerank`。重排包含混合检索。远程模式允许发送本次查询，重排仅发送单独授权的片段。检查实际模式及降级提示。

### 关闭拼写纠正与调整搜索结果

`--exact` 只使用严格关键词匹配；`--no-typo` 关闭本地拼写纠正。`--snippet N` 限制摘要长度（默认 240），`--rerank-candidates N` 控制重排候选数（2–100，默认 20），`--explain` 显示实际模式与降级。搜索终端展示文件和章节，JSON v2 保留完整 ID。ls 和 search 支持 `--tags`、`--type`、`--task`、`--commit`、`--files`、`--lang` 筛选与 `--offset N` 分页。标签需全部匹配，文件匹配任一项，提交按前缀筛选。语言根据标题或正文有无汉字粗分为 zh / en，混合语言可能误判。

本地关键词检索可依据可见标题和标签纠正单个英文词的拼写，候选不唯一时保留原词。“如何使用 DayKnow”优先展示入门章节。JSON 在 `meta.query` 和 `meta.effective_query` 保留原查询和实际检索词。`--exact` 跳过两种改写。仅终端高亮。配置远程检索模式后，即使省略 `--use-policy` 也可能外发原始查询和已授权片段。

```sh
dk search "DayKnow"
dk search "SDK" -space web -space api --limit 5
dk search "SQLite" --global --personal --json
```

示例：在空的默认库查询。JSON v2 的 `scope: global` 保留默认库的磁盘标识，`--global` 则是读取范围。

```sh
dk search SQLite --default --keyword --json
```

```json
{"schema_version":2,"ok":true,"mode":"keyword","data":[],"warnings":[],"meta":{"query":"SQLite","requested_mode":"keyword","degraded":false,"returned":0,"suggestion":""}}
```

## dk context

`dk context [QUERY] [--current-only] [--task ID] [--commit SHA] [--limit N] [--tokens N] [--budget N] [--files a,b] [--use-policy | --hybrid | --rerank]`

按预算生成带引用的上下文。`--use-policy` 使用 `agent.retrieval` 的 keyword、hybrid、rerank 或 smart 偏好。`search.mode` 只影响 `dk search`。按任务 ID 和提交前缀筛选，置顶笔记也受约束。`--limit` 限制引用篇数。

`dk context` 和 SDK 默认使用 `agent.tokens`（2000）限制估算 token 数。可用 `--tokens` 覆盖本次命令的上限。MCP 的 `get_context` 未传 `tokens` 时使用 400。三者都受字符预算 `budget`（默认 1500 个字符，包含引用）限制，任一上限先达到就停止输出。查看结果中的 `estimated_tokens` 和 `truncated` 可了解估算长度及是否截断。估算值不代表实际模型费用。

只有当前有效的知识进入 Markdown 和 `sources`。默认根据查询、匹配的文件、任务 ID 或提交前缀在本地选出最多两条 `reference_candidates`，终端将它们写到 stderr。标题和摘录合计另有最多 160 个估算 token、640 个字符的预算，同时受本次指定的更小上限约束。查看 `reference_estimated_tokens` 了解用量，传 `--current-only` 关闭历史参考。

用 `dk issue list --json` 查看全部风险。Git 检查只比较已提交的文件。对命名空间，进程需在绑定到该空间的 Git 工作区中运行，找不到匹配仓库时显示 `repository_unavailable`。核对代码后可用 `dk edit ID --commit SHA --files path --review-after YYYY-MM-DD` 更新基准。仅用 `dk verify` 延后日期仍会检查 Git 和同步来源。

## dk index

发布即更新本地全文索引。已开启远程服务且已授权的空间会自动向量化新发布版本，可能计费。`index.embedding.mode` 默认 `smart`，改用 `manual` 可关闭自动处理。详见[三种策略、重试与异步处理](remote.md#空间授权和自动向量化)。

在 `dk stats --vectors --json` 中，`pending_chunks` 包含仍未就绪的全部授权分块，其中已尝试失败的数量为 `failed_chunks`。

`dk index [--dry-run] [--rebuild] [--embed [--failed]] [--workers N] [--batch-size N] [--rate N] [--retry=N]`

### 恢复向量化与重试失败分块

增量更新或重建全文索引。--embed 复用授权向量。并发、批量、每秒请求、重试默认 2、8、4、2。`dk index --global` 依次更新默认库与活动命名空间，跨空间操作不具备整体事务性。`--dry-run` 仅汇总当前进度。`dk index --embed --failed` 只重试当前模型和版本下仍获授权且曾请求失败的分块。未发送的分块需用 `--embed` 继续。若批量任务中断，直接运行 `dk index -space web --embed` 即可继续向量化，已有向量会复用。`--failed` 与 `--dry-run`、`--rebuild` 互斥。

## dk authorize

`dk authorize [ID] [--embed] [--rerank] [--revoke]`

单篇授权需明确实际空间，空间级 --embed 涵盖当前与未来发布的笔记。仅限人工终端。`dk authorize -space web` 查看授权和进度。空间级 `--rerank` 允许现在和未来发布的候选片段参与重排，单篇排除优先。两种用途一起指定时分别确认，取消第二次不会撤销第一次。读取不授予外发权限。

```sh
dk authorize -space dayknow --embed
dk index -space dayknow --embed
dk authorize FULL_ID -space dayknow --rerank
dk authorize -space dayknow
dk authorize -space dayknow --rerank --revoke
```

## dk export

`dk export DIR [SPACE...] [--format markdown|json] [--tags a,b] [--dry-run]`

导出包含全部指定标签的已发布笔记。默认每篇一个 Markdown 文件，JSON 写入新目录的 notes.json。`--dry-run` 只返回篇数，不创建目录。`--json` 仅改变命令回执。

## dk backup

`dk backup DIR`

完整备份包括私人数据，保护备份目录。

## dk restore

`dk restore BACKUP DIR`

从可信备份恢复到新目录。

## dk mcp

v1.3.0 直接运行 `dk mcp` 启动统一知识中心。可选别名 `--hub` 与显式空间选择互斥。先通过 `list_spaces` 选择一个可写目标提交。用 `--no-space-management` 禁用空间创建、改名、归档和恢复，或用 `--read-only` 禁用全部写入。[权限说明](agents.md#统一知识中心)

在 [MCP stdio 客户端](agents.md#mcp-stdio)中配置启动命令 `dk mcp`。

`dk mcp [--hub | --space NAME ... | --default | --global] [--read-only] [--no-space-management] [--allow-hybrid] [--allow-rerank]`

### MCP 多空间读取与复核写入

固定连接同时读取多个空间时只能查询。例如 `dk mcp --space web --space api` 可召回两个项目的历史线索。复核写入需要原空间的可写连接。默认的统一入口可以跨空间读取，每次提交从 `list_spaces` 选择一个可写目标。固定到 `dk mcp --space web` 时，调用工具省略空间参数。两种连接加 `--read-only` 都会禁用写入。

**旧版迁移**　v1.2.0 的跨空间和私人范围强制只读，私人库必须同时指定 --personal 与 --allow-personal。v1.3.0 取消 MCP 私人库入口，旧参数会导致启动失败。请停用私人连接，勿直接删除参数后启动全库服务。

用 `--default` 保留原来的默认库只读范围。单个已有命名空间允许限定提交，多个空间或 `--global` 只读。MCP 排除个人空间。重排需同时允许混合检索。工具调用还要逐次选择远程模式。禁止审核、删除和授权。

| 启动命令 | 范围与能力 | 工具数 |
| --- | --- | --- |
| `dk mcp` | 统一检索、指定空间提交、管理命名空间 | 14 |
| `dk mcp --no-space-management` | 统一检索、指定空间提交 | 10 |
| `dk mcp --read-only` | 动态空间列表和统一检索 | 7 |
| `dk mcp --space web` | 已有项目内检索与提交 | 9 |
| `dk mcp --default` | 仅默认库只读 | 6 |
| `dk mcp --global` 或显式多空间 | 启动时选定的范围只读 | 6 |

只读限制始终优先。固定连接不会注册缺失的空间。所有 MCP 连接均禁止访问个人空间、修改配置、审批、删除和外发授权。若 Agent 另有终端权限，还需单独设置操作系统限制。

## dk help

`dk help [COMMAND]`

查看帮助。

## dk completion

`dk completion bash|zsh|fish|powershell [--no-descriptions]`

生成补全脚本。

### 本地检索回归

普通关键词搜索在前 40 个候选中结合标题与 Markdown 章节排序，合并仅在普通段落空行、换行格式和行尾空白上有差异的副本。`--explain` 逐条标注字面匹配位置（JSON 的 `matches`），不代表模型置信度。用 `--exact` 查看原始严格匹配，或指定 `-space` 确认来源。`go test ./internal/store -run TestManualRetrieval -count=1 -v` 会把中英文手册载入临时库，比较 12 个问题的前五命中数和平均倒数排名，全程离线。
