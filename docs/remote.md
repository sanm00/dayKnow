# 远程检索与隐私

**简体中文** | [English](remote.en.md)

远程调用默认关闭。核对服务地址后再编辑用户目录下的 config.yaml。请通过密钥管理器设置指定的环境变量，切勿将密钥值写入知识库或版本库。

```yaml
remote:
  enabled: false
  base_url: https://api.moark.com/v1
  api_key_env: MOARK_API_KEY
  embedding: Qwen3-Embedding-4B
  rerank: Qwen3-Reranker-4B
  timeout_seconds: 5
```

将 enabled 设为 true 启用。普通发布不授权外发。把 ID 替换成已发布笔记的标识符，逐篇核对正文、用途、目标和模型，再输入 authorize。融合排名前 20 的候选中至少两篇需获重排授权。查询本身也可能包含敏感信息。

```sh
dk authorize ID --default --embed
dk authorize ID --default --rerank
dk index --embed
dk search "SQLite" --default --rerank --json
dk authorize ID --default --embed --revoke
dk authorize ID --default --rerank --revoke
```

- `index --embed` 将已授权的 Markdown 正文分块发送到服务端，其中可能包含代码和敏感信息。缓存按服务地址、模型 ID、分块器版本、范围、笔记 ID、修订版本和分块摘要区分。模型出现不兼容变更时请换用新模型 ID。检索会跳过维度不兼容的向量。逐篇授权在正文版本或模型变化后需重新确认。从回收站恢复不会恢复授权。
- `search --hybrid` 允许外发本次查询以生成向量。`--rerank` 还允许将查询和获授权片段发给重排服务。CLI 搜索读取 `search.mode`，初始值为 `smart`。context、TUI 和 MCP 默认本地检索。撤销无法收回已发送的数据。请保护 SQLite 和 grants 的备份。
- 使用 HTTPS POST /embeddings 发送 model、input，读取 data[0].embedding。POST /rerank 发送 model、query、documents 和 top_n，读取 results 中的 index、relevance_score。客户端不跟随重定向。1.2.0 已使用固定测试文本验证上述 Moark 模型，实际扣费尚未核对。
- 向量服务失败或缺少可用授权时返回关键词结果和 `vector_unavailable`。重排失败时保留 RRF 顺序并返回 `rerank_unavailable`。授权候选不足时返回 `insufficient_rerank_grants`。撤销两种用途需分别运行上述两条撤销命令，并按提示输入 revoke。

## 空间授权和自动向量化

只有整个空间的内容都可发送时才使用空间授权。它与服务地址、模型、分块版本和空间标识绑定，覆盖当前及未来发布的正文，包含原始文件头和代码。空间改名会保留授权，授权不扩展至全局、个人、其他空间或 Rerank。仅交互终端可授权，SDK、MCP 和 JSON 模式无法授予权限。

```sh
dk authorize -space web --embed
dk import ./docs -space web --sync --embed
dk review -space web --batch
dk stats -space web
dk import -space web --sync --embed
dk authorize ID -space web --embed --revoke
dk authorize -space web --embed --revoke
```

**升级提示**　默认启用 `index.embedding.mode=smart`。若已开启远程服务并授予空间向量化权限，后续发布可能外发正文并产生费用。若要保留手动流程，升级后先执行 `dk config index.embedding.mode manual`，再写入或同步。

发布即更新本地 SQLite FTS5 全文索引。自动向量化只处理已启用远程服务、已获空间授权的新发布版本，包括 CLI、SDK、MCP 写入、审核发布、导入和同步。只发送缺失分块，同一笔记和模型下内容未变的分块复用缓存。草稿、单篇排除、受保护标签和检测到敏感正文或标题的笔记不会发送。

| 向量化策略 | 发布后的行为 |
| --- | --- |
| `smart`（默认） | 处理通过风险检查且时效为 `current` 的笔记。跳过要求审核的标签、已到复核日期和时效不明的笔记 |
| `auto` | 处理全部符合外发权限及敏感保护要求的新版本，包括已人工确认的复核标签笔记 |
| `manual` | 仅响应显式向量化请求，例如 `dk index --embed` 和 `dk import --embed` |

`index.embedding.async=true` 在进程内排队。MCP 可先返回发布回执，命令行和 SDK 在正常关闭时等待处理结束。设为 `false` 时提交会等待向量化。临时错误最多额外重试 `index.embedding.retry` 次，默认 3，可设置 0 到 5。失败不撤销发布。进程异常退出后用 `dk index -space web --embed` 补齐，可能产生费用。

- 明确指定 `import --embed` 时使用独立流程，已发布的匹配项立即处理，草稿任务绑定版本和授权批次，发布后只执行一次。
- 来源未经核实时，将 `review.mode` 和 `index.embedding.mode` 都设为 `manual`，省略 `--embed`。
- 单篇撤销输入 `revoke`，即使已有空间授权，排除仍跨修订生效。恢复回收站笔记后也需要重新逐篇授权才能参与向量化。
- 空间撤销清除该空间的所有模型向量缓存，保留独立的单篇授权。已发送的请求无法撤回。整库备份包含授权，恢复后请先检查。

## 连接诊断与批量请求

默认只检查本地。启用远程配置并设置密钥后，`dk doctor --remote --json` 用固定测试文本调用 Embedding 和 Rerank，可能计费。不会发送笔记。成功时返回 `local`、`embedding`、`dimensions` 和 `rerank`。

```sh
dk doctor --remote --json
dk index -space web --embed --workers 2 --batch-size 8 --rate 4 --retry=2 --json
```

仅 `index --embed` 支持以下参数。示例使用默认值。`--workers` 控制并发数（1–16），`--batch-size` 控制每批分块数（1–64），`--rate` 限制所有工作线程合计每秒请求数（1–100，含重试），`--retry=N` 设置每批额外重试次数（0–5）。只接受单条文本的服务请设 `--batch-size 1`。

批量输入为字符串数组，响应按 `data[].index` 对齐。临时错误（如 HTTP 429、408 或 5xx）从 250 ms 开始指数退避，并尊重 Retry-After。超过 30 秒时停止本轮。重试前再次检查授权。

终端进度写入 stderr。`--json` 的 `data` 报告授权分块总数 `total_chunks`、已缓存数 `cached_chunks`、就绪数 `embedded_chunks`（含缓存）、未完成数 `failed_chunks`（含中止后未发送的部分）、请求数 `requests`、重试数 `retries` 和服务报告的 `reported_tokens`（未提供时为 0）。批次失败时保留部分进度，修复后重复原命令即可复用已提交的缓存。


## 空间重排授权

先用 `dk authorize -space web` 检查。只有确定该空间现有和未来发布的候选正文片段均可发送时，才执行 `dk authorize -space web --rerank`。单篇排除优先。追加 `--revoke` 只撤销该空间的重排授权，独立单篇授权仍有效，向量缓存不变。重排候选默认 20，可用 `--rerank-candidates N` 调整。

## 仅在本地检索的笔记

写入笔记时加 `--tags sensitive`，即使已授权也跳过远程向量化和重排，本地仍可搜索。所有检索模式都检查查询、笔记标题和完整正文中的疑似凭据与个人信息。命中时仅在本地处理，不做脱敏。检测可能遗漏，保密查询请加 `--keyword`。

保护标签包括 `sensitive`、`private`、`secret`、`confidential`、`local-only`、`敏感`、`隐私`、`私人`、`私密`、`机密` 和 `仅本地`。匹配时忽略大小写和开头的 `#`。按保护标签筛选或检索范围包含私人库时，整次查询留在本地。其他搜索仍可能发送查询和其他获准笔记的片段。检测覆盖常见的凭据赋值、私钥头、邮箱及部分手机号和身份证号格式。已发送的数据无法追回。

## 按需重排和查询缓存

`--smart` 先做本地检索。证据不足或需要比较时，只有 `remote.enabled` 已开启且存在已授权向量，才可能发送原始查询做向量化。重排还需要至少两个单独获准的候选片段，关键词和向量首选相同时跳过。范围包含私人笔记、带双引号或反引号、识别为敏感的查询都只走本地。用 `--keyword` 可强制本地检索。

`--auto` 在有已授权文档向量时允许外发查询做向量化。关键词与向量首选相同，或获得重排授权的候选少于两篇时跳过重排。其他情况下可发送查询和获准片段。通过 `mode` 与 `warnings` 检查降级。普通搜索遵循 `search.mode`。

`--cache` 需配合向量、混合、重排、Auto 或 Smart 模式显式启用。在 index.sqlite 中保存查询摘要哈希与向量，按端点、模型、维度和所选空间隔离。哈希和向量也应妥善保护。有效期 24 小时，使用时清理过期项，全库至多 1,024 条。每次检索重新检查授权。基线脚本的查询复用机制独立。

```sh
dk search "SQLite" -space web --auto --cache --explain
dk stats --cache
dk stats --usage --embed-price 1 --rerank-price 2
dk cache clear
```

`dk stats --cache` 汇总有效条目及上次清理后的命中率。`dk cache clear` 清除全库查询向量与命中计数，保留文档向量。`--usage` 显示自启用计时以来的接口平均耗时。示例价格为同币种每百万 token 的假设单价。按接口类型汇总全部模型已报告的正用量估算，null 表示未定价或未知，实际费用请核对账单。
