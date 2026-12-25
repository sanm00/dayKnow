# 多服务商基线与真实库评测

**简体中文** | [English](benchmark.en.md)

在 DayKnow 源码根目录使用 Go 1.25+。首次运行可能下载 Go 依赖。输出是 JSON，诊断写入 stderr。建议将含问题和报告的文件放在仓库外。

## 多服务商检索基线

在源码根目录运行（Go 1.25+）。默认只用临时库和[固定的 24 条中英文样本](../internal/store/testdata/retrieval.tsv)，不调用模型。K=10 时，FTS5 / BM25 前十命中 17/24，Recall@10 为 0.7083，MRR@10 为 0.6667。

```sh
./scripts/benchmark.sh --k 10
cp scripts/providers.example.yaml "$HOME/dayknow-providers.yaml"
```

编辑[配置模板](../scripts/providers.example.yaml)的本地副本，替换 `other` 的 HTTPS 地址与模型名，在本机设置各自的密钥环境变量。只使用自己核对过的配置。以下命令会向两家服务发送合成文本和问题，可能计费。若只对比 Embedding，去掉 `--rerank`。

```sh
./scripts/benchmark.sh --providers "$HOME/dayknow-providers.yaml" \
  --provider moark,other --k 10 --live --rerank > "$HOME/dayknow-results.json"
```

先检查 `Comparable`，再比较各服务商的纯向量、RRF 混合和重排结果。脚本核对样本、参数、关键词排名与授权覆盖范围，降级会单独标记。

每个配置代表一种服务商与模型组合，同一服务商可定义多个名称。接口需支持 HTTPS Bearer、OpenAI 兼容的 `/embeddings`，开启重排时还需 `/rerank` 返回 `results[].index` 和 `relevance_score`。每个配置只填写 `api_key_env` 的变量名。若某家只支持单条输入，为所有配置统一使用 `--batch-size 1`。默认每批 8 个分块。

脚本按指定顺序逐家运行。合成测试固定文档 ID，每家使用独立的临时索引。`Baseline` 标识文档、标注、K 和测试选项，`Coverage` 标识可用向量分块与重排授权。多配置报告的 `Providers` 按配置名列出结果。至少两组通过检查且指纹与关键词排名一致时 `Comparable` 才为真。不同网络条件、模型分词与计费规则仍会影响延迟和费用。

真实库可在下方命令追加 `--providers 文件 --provider 名称`。每个地址和模型需要自己的授权及向量缓存。单篇授权或空间授权切换模型时可能替换原授权，建议逐家准备、逐家运行，核对两份报告的指纹、关键词排名和降级计数后再比较。配置只在本次运行生效。

`--extended` 新增 96 条中英文改写，本地前十命中 78/120。 `--reuse-query` 仅适用于 `--live`。同一次运行的各模式可复用相同端点、模型和查询的成功向量，退出即清空。120 题启用重排时，预计请求从 485 降到 245 次，已有文档缓存时从 482 降到 242 次。计时包含缓存命中，比较延迟时请关闭此选项。

## 先用合成样本

```sh
./scripts/benchmark.sh
# 在本机安全设置 MOARK_API_KEY 后运行
./scripts/benchmark.sh --live --rerank > /tmp/dayknow-sample.json
```

默认只测关键词。合成模式在临时库中创建并审核[这 24 篇短笔记](../internal/store/testdata/retrieval.tsv)，结束后清理。请先检查样本。未指定配置文件时，`--live` 允许向 https://api.moark.com/v1 发送固定探测文本、合成正文和问题，使用 Qwen3-Embedding-4B 和 Qwen3-Reranker-4B。`--rerank` 另允许发送获准重排的片段。完整样本正常约 101 次请求，可能计费。只想验证连接可用 `dk doctor --remote`。

## 再用真实笔记

选择一个空间，确认已发布笔记和向量覆盖率。参见[远程配置与授权](remote.md)。已有索引可直接复用。必要时单独执行 `dk index -space web --embed`，该命令会外发已获授权的正文分块。

```sh
dk ls -space web --json
dk stats -space web --json
```

在本地创建 UTF-8 TSV 文件，首行是 `query` 与 `ids`，中间使用制表符。下面的命令生成模板。将问题和占位符换成自己的问题和完整笔记 ID。多个正确 ID 用英文逗号分隔。每行代表一个问题，建议先选 3 至 5 条查询，包含关键词、同义改写和跨语言查询。

```sh
printf 'query\tids\n如何恢复数据库？\tID_A,ID_B\nSQLite 写锁\tID_C\n' > "$HOME/dayknow-cases.tsv"
./scripts/benchmark.sh --space web --cases "$HOME/dayknow-cases.tsv" --k 5
./scripts/benchmark.sh --space web --cases "$HOME/dayknow-cases.tsv" --k 5 --live --rerank > "$HOME/dayknow-result.json"
```

默认库把 `--space web` 换成 `--default`。库路径依次取 `--home`、`DAYKNOW_HOME`、`~/.dayknow`。脚本不为真实笔记审批、授权或生成向量。先校验标注 ID。真实库的 `--live` 使用现有 Moark 配置和缓存，向嵌入模型发送固定探测文本（指定 `--rerank` 时也探测重排），再将问题送给嵌入服务。仅在同时指定 `--rerank` 时发送问题及已授权候选片段给重排服务。候选来自整个所选范围，可包含标注之外的笔记。授权候选少于两篇会导致重排降级。请只使用可外发的问题。真实库每个问题最多 4 次请求，另有 2 次探测。

## 保留合成库和对比报告

默认临时库在退出时清理。`--keep` 在 `.benchmark/` 下创建独立库，`--data-dir DIR` 可指定父目录。`--reuse` 只打开匹配样本、模型、远程模式的已有库。不要手工添加笔记。真实库不接受这些参数。复用仍会调用已启用的查询和重排服务。

```sh
./scripts/benchmark.sh --keep --output benchmark.json
./scripts/benchmark.sh --reuse --compare benchmark.json --output benchmark-next.md
```

`--output` 只创建新文件，标准输出保留 JSON。单次报告支持 Markdown 和 `--compare`。对比要求成功的 JSON 基线、相同样本、K、模式和授权覆盖。`Delta` 为本次减历史值。Top1/3/5 是前 min(K,N) 的命中率。平均延迟和 P50/P95/P99 用毫秒表示。`Usage.Endpoints` 按接口列出请求数、累计耗时、失败、用量字段分布及显式零值。优先读取 `total_tokens` / `totalTokens`，其次 `input_tokens` / `inputTokens`、`prompt_tokens` / `promptTokens`，后两项仅为输入量。missing、unknown、invalid 分别指缺失、不认识的字段和无效值。不要把未报告或零值当作免费。

## 判读报告

- `Passed` 表示所有选定模式均无降级且各自至少命中一个问题。失败返回非零退出码。这是最低功能检查，质量验收请比较同一批标注下各模式的表现。
- `Recall` 为前 K 条命中相关 ID 比例的逐题均值，`MRR` 为首个命中排名倒数均值，`P95ms` 为检索延迟第 95 百分位，包含网络耗时。默认 K 为 10。
- `Ranks` 按问题顺序记录首次命中位置，0 为未命中，-1 为降级。仅 `Valid` 样本参与统计。先检查 `Degraded` 和 `Warnings`。`vector_unavailable` 请查向量缓存、授权和网络，`insufficient_rerank_grants` 请核对候选授权。不同模式的有效样本不同时不宜直接比较。
- `Usage` 统计请求数和服务返回的可识别用量。若 `ResponsesWithUsage` 小于 `Requests`，用量不完整。`Batch` 只列合成库建索引的子集，不能重复累加。费用以服务商账单为准。报告不含密钥、正文或查询文本。

## 查询缓存与用量诊断

首次用 `--keep` 留存合成库，后续可换成 `--reuse`。以下命令发送合成内容并可能计费。

```sh
./scripts/benchmark.sh --extended --live --rerank --keep --reuse-query
```

各模式的 `QueryRequests`、`QueryCacheHits`、`QueryNetworkMs` 分别记录查询向量调用数、缓存命中数和调用累计毫秒。`--compare` 要求 `ReuseQuery` 一致。`Usage.Endpoints` 下的 `UsageFields` 按字段路径统计类型次数，如 `integer_zero`、`integer` 和 `decimal`，不保存字段值。零值或未知用量都不能说明免费。

## 本地生成标注与回归检查

先在本地生成标注草稿。只导出一个空间或默认库中已发布且有效的笔记标题和 ID。文件可能包含敏感信息，默认权限为 `0600`，已有文件不会被覆盖。请把标题改写为真实问题，核对目标 ID，再开始评测。直接用标题测量容易高估检索质量。

```sh
./scripts/benchmark.sh --space dayknow --generate-cases "$HOME/dayknow-cases.tsv"
```

生成时仅允许 `--home` 和一个来源（`--space` 或 `--default`）。不调用模型。人工复核后运行以下命令。

```sh
./scripts/benchmark.sh --space dayknow --cases "$HOME/dayknow-cases.tsv" --output "$HOME/base.json"
./scripts/benchmark.sh --space dayknow --cases "$HOME/dayknow-cases.tsv" --compare "$HOME/base.json" --check-regression --max-p95-increase 25 --output "$HOME/check.md"
```

单独使用 `--compare` 只报告差异。`Delta.Improved` 和 `Delta.Worse` 列出首个正确结果排名变化的题号（从 1 开始，未命中排最后）。`--check-regression` 检查每个模式的 Recall、MRR、Top1，任一降低即失败。`--max-p95-increase 25` 允许 P95 最多增加 25%，旧 P95 为零时无法计算也会失败。两项可独立使用，触发时保留报告、设置 `Passed=false` 并返回非零。网络和短查询耗时容易波动，默认不检查延迟。

### 对比本地检索模式

基线脚本同时运行 `keyword`（基础 BM25）和 `guided`（本地 CLI 排序）。`--docs` 在临时库离线评测中英文手册，禁止远程调用。指定 `--compare` 和 JSON 输出时自动生成同名 Markdown 报告，请使用新文件名。质量检查覆盖 Recall、MRR 和 Top1，追加 `--max-p95-increase 25` 可限制 P95 增幅不超过 25%。旧报告没有 Guided 时只对比共有模式。手册内容变化后需重新建立基线。

```sh
./scripts/benchmark.sh --docs --k 5 --output manuals.json
./scripts/benchmark.sh --docs --k 5 --compare manuals.json --check-regression --output manuals-next.json
```

## 文档与路由验收

[清单](../scripts/benchmark/testdata/documents.txt)只包含 28 篇 Markdown。Guided 和 Smart 共用[开发与验收题集](../scripts/benchmark/testdata/documents.tsv)和独立的[复核题集](../scripts/benchmark/testdata/verification.tsv)。用 `dev` 测 66 道开发题、`accept` 测 100 道验收题、`verify` 测 50 道复核题。省略模式时使用 Guided。评测使用临时库，拒绝远程参数。

```sh
./scripts/benchmark.sh --documents dev --output guided-dev.json
./scripts/benchmark.sh --documents accept --mode smart --output smart-accept.json
./scripts/benchmark.sh --documents verify --mode smart --output smart-verify.json
./scripts/benchmark.sh --routing --output routing.json
```

请使用新文件名。`--routing` 同时运行 Smart 验收集和六种模式的 120 道合成题，后者使用进程内模拟模型。请求数不能用于推算真实账单。详见[基线和验收门槛](../reports/README.md)。`--v7`、`--v9`、`--v10` 分别是 `--synthetic`、`--documents`、`--routing` 的别名。报告保留数据集版本，便于对比。

CI 还检查锁定版本的 Cobra 依赖中的 17 篇 Markdown。原始题组、唯一章节题组各有 20 道正例、6 道负例，两组均须独立通过全部 Smart 门槛。原题重复标记仍按首次出现的章节定位。Section@10 检查前十条实际返回的摘录，包含关联调用示例，每个目标只计一次。

CI 每个平台保存 10 份离线 JSON 报告，保留 14 天。可在本地指定一个新的绝对路径，例如 `DK_COBRA_DOCS="$(go list -m -f '{{.Dir}}' github.com/spf13/cobra)" DK_BENCHMARK_DIR="$PWD/.benchmark/run-1" go test -count=1 ./scripts/benchmark`。只有独立的 **Live synthetic benchmark** 工作流会向 Moark 发送固定样本。在 main 上手动触发，需提供 `MOARK_API_KEY` Secret 并确认可能计费。该流程不读取个人库。

## 合成评测

从仓库根目录运行。使用临时库，拒绝真实库、远程调用和复用目录选项。默认 100 篇，可选 1000 或 10000。万篇模式需要创建数万个临时文件，可能耗时数分钟。

```sh
./scripts/benchmark.sh --synthetic --size 100 --output benchmark-base.json
./scripts/benchmark.sh --synthetic --size 100 --compare benchmark-base.json --check-regression --output benchmark-next.json
```

- 前 120 题沿用扩展集。其后按 [synthetic.tsv](../scripts/benchmark/testdata/synthetic.tsv) 的行序，每篇依次测试原语言、跨语言、标识符和改写。固定 72 篇目标笔记，增加运维、配置、代码等干扰文档。每题只有一个目标。分组的 Found 和 First 分别统计前 K 和首位命中数。
- 另有 24 道无答案题，任意返回即记一次误召回。题目在 [synthetic.go](../scripts/benchmark/synthetic.go) 中。V7.Missed 和 V7.FalsePositives 分别从 1 编号。误召回率升高也会触发质量回归。旧报告须同规模、同题集、同 K。
- 延迟和平均分配字节只计算 312 道有答案题。AllocBytesPerQuery 来自 Go 运行时总分配量的差值，不能代表峰值内存。RebuildMS 只统计重建 FTS 索引。离线运行不产生模型请求。
- `go test ./scripts/benchmark -run '^TestSyntheticRegression$'` 在 CI 中通过常规 Go 测试执行。100 篇、K=10 时 Guided 的最低 Recall 为 0.95，最低 MRR 为 0.90，最低首位命中率为 0.85，误召回率最多 0.125。合成集适合检测回归，真实库的效果需要另行验证。

## 隐私专项验收

运行 `make check-privacy`。仅使用临时库、合成数据和模拟模型响应，运行前无需配置密钥。常规 CI 的 Go 测试和 MCP 冒烟测试也覆盖这一组检查。

[共享样本](../internal/privacy/testdata/acceptance.json)包含 21 条应脱敏和 7 条应保留的文本。每条标注预期完整输出，正例还标注类型。全部样本必须通过，误报、漏报、值残片、位置错误或丢失指定上下文均会导致失败。Go 测试逐条核对 Unicode 码点区间以及 Embedding、Rerank 请求中的实际文本。MCP 进程核对写入回执、统一与固定连接读取和来源核验。

额外回归覆盖分块与截断、敏感查询留在本地、保护标签与撤权、空间别名和过期修订、错误关联、草稿冲突回滚、跨版本索引修复。真实 Codex 会话和服务商账单核对独立执行。
