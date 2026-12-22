# DayKnow

**简体中文** | [English](README.en.md)

[![CI](https://github.com/sanm00/dayKnow/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/sanm00/dayKnow/actions/workflows/ci.yml)
[![Go 1.25+](https://img.shields.io/badge/Go-1.25%2B-00ADD8)](https://go.dev/dl/)
[![MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

DayKnow 是面向人和 AI Agent 的本地优先知识库。用 Markdown 保存知识，用可重建的 SQLite FTS5 索引检索。CLI、终端界面、Go SDK 和 MCP 共享同一份数据。默认离线，标准流程无需模型、密钥或后台服务。

[命令手册](docs/cli.md) · [五分钟上手](#五分钟上手) · [选择空间](#选择空间) · [批量导入](#批量导入-markdown) · [参与贡献](CONTRIBUTING.md) · [配置远程向量模型、混合检索与 Rerank](#远程向量模型混合检索与-rerank)

## 安装

在 macOS 或 Linux 上用 Go 1.25+ 从源码安装。只有显式使用 Git 路径时需要支持 `--path-format=absolute` 的 Git。

```sh
git clone https://github.com/sanm00/dayKnow.git
cd dayKnow
go test ./...
CGO_ENABLED=0 go install ./cmd/dk
export PATH="$(go env GOPATH)/bin:$PATH"
dk --version
```

使用 `-space` 和 `dk import` 请从当前源码构建。Homebrew 配方锁定的 1.0.0 尚无批量导入功能。如果设置了 GOBIN，将它加入 PATH。也可使用 `make build` 生成 `bin/dk`。预编译包、Homebrew 配方及校验方法见[安装与发布](docs/distribution.md)。

## 五分钟上手

`dk init` 默认在 `~/.dayknow/` 创建 `config.yaml` 和 `index.sqlite`。重复运行保留已有配置与笔记。初始化不会导入文件或调用远程模型。

```sh
dk init
dk doctor
printf '# SQLite 写锁\n写事务内避免远程请求。\n' | dk add - --default --type solution --json
dk review
```

复制草稿 ID，将 `dk review ID` 中的 ID 替换为实际值。在交互终端输入 `publish` 批准，或输入 `reject 缺少来源` 驳回。其他输入保留草稿。审核之前，草稿不会出现在常规搜索中。

```sh
dk ls
dk search '写锁 SQLite' --json
dk context '写锁' --tokens 400 --json
dk
```

直接运行 `dk` 打开 TUI。按 `/` 搜索，方向键选择，Enter 查看，Tab 切换审核，详情页按 a 批准或 r 驳回。按 g 回全局、d 选默认、s 选私人、t 看用量、PgUp/PgDn 翻页，p 输入空间名或 Git 路径，留空回到全局，i 查看索引与配置摘要，u 更新索引，q 退出。

宽屏 TUI 同时显示空间、结果和预览。本地搜索支持拼写纠正，“如何使用”类问题优先显示入门章节。`--exact` 跳过改写，`--no-color` 关闭高亮。`search.mode` 仅在指定 `--use-policy` 时生效，此时可能外发查询。

```sh
dk search "如何使用 DayKnow" --limit 3
dk stats --tags
dk stats --usage
dk context --task T42 --limit 3
dk export ./out --format json --tags guide --dry-run
```

`dk stats --usage` 汇总全库已报告 token，区分零值与未报告，仅供参考。`dk index -space web --embed --failed` 可重试此前失败且仍获授权的分块，可能计费。去掉 `--failed` 可继续所有未完成分块。

### 查看状态和配置

`dk status` 汇总全局与未归档项目。`dk stats` 保留分空间明细。`dk doctor` 默认在本地核对配置、SQLite 和默认库全文索引，检查项目可加 `-space web`。配置更新会重写 YAML，密钥只放在环境变量中。

```sh
dk status
dk status -space web --json
dk config
dk config remote.timeout_seconds 30
dk config remote.enabled
```

## 选择空间

| 搜索命令 | 实际范围 |
|---|---|
| `dk search SQLite` | 默认库和所有活动命名空间，不含私人库 |
| `dk search SQLite --global` | 同上 |
| `dk search SQLite --default` | 仅默认库 |
| `dk search SQLite --personal` | 仅私人库 |
| `dk search SQLite -space web` | 仅 web |
| `dk search SQLite -space web -space api` | web 和 api |
| `dk search SQLite --default -space web` | 默认库和 web |
| `dk search SQLite --default --personal` | 默认库和私人库 |
| `dk search SQLite --global --personal` | 全局范围加私人库 |

`dk ls`、`dk search` 和 `dk show` 默认读取默认库和全部活动命名空间（`--global`）。仅默认库用 `--default`。写入、`context` 和 `mcp` 未指定目标时选择默认库。旧版 `--global` 写入命令需改用 `--default`。不自动识别工作目录。

```sh
dk import ./docs -space web --dry-run
dk import ./docs -space web
dk review -space web
dk review ID -space web
dk search "OAuth" -space web
dk search "OAuth" -space web -space api --default
dk context "OAuth" -space web -space api --json
```

重复 `-space` 可跨项目，`--default` 加入默认库，`--personal` 显式加入私人知识。`--global` 仅可与 `--personal` 组合。输入 `publish` 发布一篇。仅当信任全部列出的 CLI 导入文件时，才运行 `dk review -space web --approve-all` 并交互确认。

```sh
dk ls
dk search "SQLite" --global --personal
dk search "SQLite" -space web --default --limit 3
dk show ID -space web
```

## 空间管理与同步

首次写入会记录空间名。`dk space` 列出空间，`dk space web` 查看详情，`dk stats` 汇总全局和活动空间。旧版空间若只显示哈希，可用 `dk space claim web` 按原名认领。

```sh
dk import ./docs -space web --sync
dk review -space web --batch
dk import -space web --sync --dry-run
dk import -space web --sync
dk space rename web frontend
dk space frontend
```

同步由命令触发，每个目标记住最近一次成功保存的来源。源文件删除不会删除笔记。批量审核仍需逐篇确认。`dk space rm frontend` 需要输入空间名确认归档，可用 `dk space restore frontend` 恢复。按 p 后用上下键选择 TUI 空间。

正文写入 `[[笔记ID]]` 后，通过 `dk show ID -space frontend --links` 查看引用、反向链接和相关笔记。`dk backup DIR` 包含个人知识及授权，请保管好备份。仅需分享正文时用 `dk export DIR -space frontend`。详见[命令手册](docs/cli.md)。

## 批量导入 Markdown

已有 Obsidian 笔记、项目文档或其他 Markdown 文件时，可以直接复制为待审草稿。导入保留源文件，默认离线，不会自动发布。先执行 `dk init`，再把示例目录换成你的知识库路径。

```sh
dk import "$HOME/Knowledge" --default --tags imported --dry-run
dk import "$HOME/Knowledge" --default --tags imported --json
dk review --default
```

运行 `dk review ID --default` 检查内容并输入 `publish`。可合并多个输入，例如 `dk import ./docs ./README.md -space web`。个人知识使用 `--personal`，审核时也要指定相同范围。

| 需求 | 做法 |
| --- | --- |
| 只预览计划 | `--dry-run` 不写入，计数表示预计操作 |
| 仅扫描当前层 | `--recursive=false`。默认递归查找 .md、.markdown，忽略点文件、隐藏子目录、符号链接和当前知识库目录 |
| 合并标签或指定类型 | `--tags go,sqlite --type guide`。读取 YAML 文件头的 title、tags、type，类型参数优先。无标题时用首个一级标题或文件名 |
| 保留不同路径下的相同副本 | `--dedup=false`。默认在目标范围按原始字节去重，包含待审、已发布和回收站中的笔记 |

**再次导入**时，相同路径且内容没变的文件会跳过，即使更换了标签参数。已发布的源文件变化后生成同一 ID 的修订草稿。已有待审、被驳回或已删除的版本遇到源文件变化会报冲突，原文保持不变。删除源文件不会删除知识库中的副本。路径变化按新来源处理。

`--json` 的 `data` 包含 `created`、`revised`、`skipped`、`failed` 和逐文件 `items`。部分失败时退出码为 1，已成功的草稿保留。检查 `items[].error`，修复后重跑同一命令即可。输出包含本地路径，分享前请脱敏。

> 原始文件头也保留在正文中。外部文件不能指定受管 ID、审批状态或外发授权。启用远程模型前请检查正文和文件头是否含敏感信息。`dk import` 不会持续监控目录，也不会复制附件。

## 远程向量模型、混合检索与 Rerank

默认的 `dk search` 在本地用 BM25 匹配关键词。启用混合检索后，DayKnow 还会在本地比较向量的余弦相似度，再用倒数排名融合（RRF）合并两路结果。可选的 Rerank 会对获授权的候选片段重新排序。

### 1. 配置模型

在 `~/.dayknow/config.yaml` 中更新已有的 `remote` 段，保留自己的其他设置。下面以 Moark 为例。用密钥管理器将 `MOARK_API_KEY` 注入运行 `dk` 的环境，`api_key_env` 只填变量名。自动化测试使用模拟响应，另有用户提供的[真实模型基线](docs/baseline.md)。 `base_url` 可改为自定义 HTTPS 地址。Embedding 和 Rerank 共用此地址和密钥，分别调用 `/embeddings` 和 `/rerank`。更换地址后，请重新核对授权并建立向量索引。

```yaml
version: 1
limit: 10
budget: 1500
remote:
  enabled: true
  base_url: https://api.moark.com/v1
  api_key_env: MOARK_API_KEY
  embedding: Qwen3-Embedding-4B
  rerank: Qwen3-Reranker-4B
  timeout_seconds: 5
```

### 2. 授权正文并建立向量索引

**批量导入时可选择空间授权。** 只有确认整个空间当前和未来发布的正文都能发送给指定服务时，才在终端输入 `authorize`。授权只涵盖 Embedding，不含 Rerank。对已经发布的知识，授权后直接执行 `dk index -space web --embed` 即可。

```sh
dk authorize -space web --embed
dk import ./docs -space web --sync --embed
dk review -space web --batch
dk stats -space web --json
dk import -space web --sync --embed
```

导入时仅处理本次匹配的已发布内容。新草稿和修订稿在人工输入 `publish` 后自动向量化。每次同步都要显式加 `--embed` 才会安排新任务。失败时用 `dk index -space web --embed` 补齐。用 `dk authorize -space web --embed --revoke` 撤销空间授权。独立单篇授权仍然有效。

**逐篇授权**适合混有敏感资料的知识库。

用 `dk ls` 找两篇已发布、可发往服务商的笔记，将下方的 `ID_A` 和 `ID_B` 换成实际 ID。每次授权请在交互终端核对正文、目标和模型，再输入 `authorize`。发布笔记不会自动授权外发。

```sh
dk ls --default
dk authorize ID_A --default --embed
dk authorize ID_B --default --embed
dk index --embed --json
dk search "SQLite" --default --hybrid --json
```

`index --embed` 会处理当前范围内所有获授权的正文分块，并按模型和版本复用本地向量缓存。`--hybrid` 允许将本次查询发送给嵌入服务。只想做混合检索时，到这一步即可。

默认只检查本地。启用远程配置并设置密钥后，`dk doctor --remote --json` 用固定测试文本调用 Embedding 和 Rerank，可能计费。不会发送笔记。成功时返回 `local`、`embedding`、`dimensions` 和 `rerank`。

```sh
dk doctor --remote --json
dk index -space web --embed --workers 2 --batch-size 8 --rate 4 --retry=2 --json
```

批量向量化只处理已授权内容。失败后重复命令即可续跑，详见[参数和进度](docs/cli.md#dk-index)与[离线评测](docs/evaluation.md)。

### 3. 可选重排

```sh
dk authorize ID_A --default --rerank
dk authorize ID_B --default --rerank
dk search "SQLite" --default --rerank --limit 5 --json
```

`--rerank` 已包含混合检索，会将查询和获授权的片段发给重排服务。融合排名前 20 中至少需要两篇有重排授权的候选。查看 JSON 顶层的 `mode` 和 `warnings`。`reranked` 表示完成重排，`hybrid` 表示使用融合排序，向量不可用时回退到 `keyword`。授权撤销和故障排查见[远程检索与隐私](docs/remote.md)。

## 写入、修订与恢复

| 操作 | 命令 |
| --- | --- |
| 在编辑器中新建草稿 | `dk new "部署说明" --default --pin` |
| 从文件导入 | `dk add note.md --default --tags git,ci --task DEV-42` |
| 修订已发布笔记 | `dk edit ID` |
| 修改待审或已驳回的草稿 | `dk edit ID --draft` |
| 查看 / 筛选待复核知识 | `dk show ID` / `dk ls --stale` |
| 移入回收站 / 查看 / 恢复 | `dk rm ID` / `dk ls --trash` / `dk rm ID --restore` |
| 更新或重建当前范围索引 | `dk index` / `dk index --rebuild` |

编辑器取自 EDITOR，默认 vi。new 和 edit 可用 `--file PATH` 或 `--file -` 输入正文。每篇笔记只能有一份待处理修订，审核前原版继续可读。删除前需解决待审修订。非交互删除和恢复必须同时传 `--yes --revision REV`。

项目笔记可用 `--commit SHA --files path1,path2` 记录基准，用 `--review-after YYYY-MM-DD` 设置复核日期。到期、文件变更或无法核实时可搜索，自动构建上下文时跳过。日期按 UTC 计算，Git 检测只比较已提交内容。

## 数据与权限

SQLite 损坏时仍可执行 `dk backup DIR`。从可信备份恢复到新目录时，若已发布笔记与审核记录不符，恢复会停止。保留原库，核对备份来源后重试。

- 默认目录为 `~/.dayknow`，CLI 支持 `--home` 和 `DAYKNOW_HOME`。用 `dk backup` 一并保存配置、空间映射、同步来源、笔记和权限文件。手改已发布文件会导致审核摘要失效，请使用 edit。丢失 index.sqlite 后在每个项目重建，个人范围单独执行 `dk index --personal --rebuild`。
- 访问旧版 Git 项目知识或核对提交文件时，用 `-space .` 或 `-space /path/to/repo`。同一仓库的 worktree 按 Git 公共目录共享知识，移动公共目录会改变标识。`web` 与 `./web` 是两个独立空间。纯名称空间没有关联仓库，无法核对 Git 文件版本。
- 私人知识需显式指定 `--personal`。MCP 还需 `--allow-personal`，且强制只读。读取不授予远程外发权限。
- 默认按 BM25 排序，支持中文单字和连续双字短语，多词同时匹配。可选向量搜索与重排需要独立授权。详见[远程模型与隐私](docs/remote.md)。

## 开发模式与检索基线

只做评测时，克隆仓库后进入 `dayKnow` 根目录，使用 Go 1.25+。`benchmark.sh` 通过 `go run ./scripts/benchmark` 运行当前工作区源码，改完代码直接重跑即可。合成测试无需安装或预先编译 `dk`，也无需执行 `dk init`。

### 离线开发与回归测试

```sh
go mod download
./scripts/benchmark.sh --k 10
./scripts/benchmark.sh --extended
```

首次下载依赖需要网络。以下命令均不调用远程模型，无需 API Key。

| 命令 | 用途 |
|---|---|
| `go test ./...` | 运行所有包的测试 |
| `make check` | 运行测试、静态分析和格式检查 |
| `./scripts/evaluate.sh quality` | 用模拟模型检查检索质量回归 |
| `./scripts/evaluate.sh scale` | 测试 100、1,000 和 10,000 篇笔记的导入、同步、索引与查询性能 |
| `./scripts/benchmark.sh` | 测量本地关键词检索基线，默认 K 为 10 |

脚本在临时库中使用[24 条固定中英文样本](internal/store/testdata/retrieval.tsv)，结束后自动清理，不访问现有知识库。FTS5 / BM25 前十命中 17/24，Recall@10 为 0.7083，MRR@10 为 0.6667。

`--extended` 新增 96 条中英文改写，本地前十命中 78/120。 `--reuse-query` 仅适用于 `--live`。同一次运行的各模式可复用相同端点、模型和查询的成功向量，退出即清空。120 题启用重排时，预计请求从 485 降到 245 次，已有文档缓存时从 482 降到 242 次。计时包含缓存命中，比较延迟时请关闭此选项。

### 用 Moark 验证合成样本

在运行脚本的终端中通过密钥管理器设置 `MOARK_API_KEY`。`--live` 会发送合成正文和查询，可能产生费用。加上 `--rerank` 可在关键词、纯向量和 RRF 混合检索之外评测重排。

```sh
./scripts/benchmark.sh --live --rerank > "$HOME/dayknow-sample.json"
```

要保留合成数据并对比两次运行，可执行以下命令。测远程模型时，两次都追加 `--live --rerank`。复用只节省文档向量化，查询和重排仍会计费。见[实测基线](docs/baseline.md)。

```sh
./scripts/benchmark.sh --keep --output benchmark.json
./scripts/benchmark.sh --reuse --compare benchmark.json --check-regression --output benchmark-next.md
```

`--check-regression` 在 Recall、MRR 或首位命中率下降时返回非零。可另加 `--max-p95-increase 25` 检查各模式 P95 增幅是否超过 25%。[v3 实测](docs/baseline.md)中查询复用将请求数从 482 降至 242。

### 评测已有知识库

先在本地生成标注草稿。只导出一个空间或默认库中已发布且有效的笔记标题和 ID。文件可能包含敏感信息，默认权限为 `0600`，已有文件不会被覆盖。请把标题改写为真实问题，核对目标 ID，再开始评测。直接用标题测量容易高估检索质量。

```sh
./scripts/benchmark.sh --space dayknow --generate-cases "$HOME/dayknow-cases.tsv"
```

远程评测前确认所选空间已发布笔记、已启用上文的 Moark 配置，并已为授权内容建立向量索引。脚本复用现有缓存，不会自动审批、授权或生成笔记向量。

也可以手动准备 UTF-8 文件 `$HOME/dayknow-cases.tsv`，首行为 `query` 和 `ids`，两列用制表符分隔。每行填写一个问题和对应的完整笔记 ID，多个 ID 用英文逗号分隔。将示例中的 `dayknow` 换成你的空间名，默认库使用 `--default` 替换 `--space dayknow`。

```sh
./scripts/benchmark.sh --space dayknow --cases "$HOME/dayknow-cases.tsv"
./scripts/benchmark.sh --space dayknow --cases "$HOME/dayknow-cases.tsv" \
  --live --rerank > "$HOME/dayknow-results.json"
```

第一条仅测本地关键词。第二条会发送问题和已获重排授权的候选片段，候选可能包含标注之外的笔记。请先确认内容可以外发。查看 JSON 时先检查 `Degraded` 和 `Warnings`，再比较 `Recall`、`MRR` 与 `P95ms`。`Usage` 仅统计服务返回的用量。

## Agent 与开发集成

`dk context QUERY --hybrid` 允许发送任务查询，改用 `--rerank` 可重排已授权的候选片段。文件提示留在本地。置顶和文件匹配优先。`sources` 列出完整引用标题的 ID、版本及来源，预算只计算 Markdown。检查 `mode`、`warnings` 和 `truncated` 后再引用。

MCP 默认仅本地检索。只有用户允许外发任务查询时，才用 `dk mcp -space web --allow-hybrid` 启动，并在 `get_context` 或 `search_knowledge` 中传 `hybrid: true`。重排还需启动时加 `--allow-rerank` 且调用时传 `rerank: true`。仅已授权片段可参与重排。服务端拒绝超出启动权限的请求。

[Codex 与 Claude Code 接入指南](docs/agents.md)

启动 `dk mcp -space web` 访问单个空间，或用 `dk mcp -space web -space api --default` 只读访问多个来源，通过 stdio 接入。可参考[中文说明](skills/dayknow/SKILL.zh.md)，将 [Skill](skills/dayknow/SKILL.md) 复制到 Agent 的技能目录。Go 1.25+ 项目可导入 `github.com/sanm00/dayKnow`，参考 [DevFlow 示例](examples/devflow/context.go) 和 [SDK、CLI、MCP 契约](docs/api.md)。SDK 不包含人工审批接口。

[更新记录](CHANGELOG.md) · [开发计划](ROADMAP.md) · [源码研究](docs/research.md) · [产品草案](docs/product.md) · [架构草案](docs/architecture.md)

### Agent 检索偏好

`agent.retrieval` 可选 `keyword`（默认）、`hybrid` 或 `rerank`。配置本身不会触发外发。仅在用户允许发送本次任务查询时加 `--use-policy`。重排还需片段单独授权。

```sh
dk config agent.retrieval rerank
dk context "SQLite" -space web --use-policy --json
```

## 社区与许可

[贡献指南](CONTRIBUTING.md)介绍了如何运行测试和提交 PR。缺陷与功能建议请提交到 [Issues](https://github.com/sanm00/dayKnow/issues)。安全问题请[私下报告](SECURITY.md)。参与协作时请遵守[行为准则](CODE_OF_CONDUCT.md)。

DayKnow 采用 [MIT 许可证](LICENSE)。分发副本或代码的重要部分时，请保留版权和许可声明。第三方依赖遵循各自的许可证。

### 本地检索回归

普通关键词搜索在前 40 个候选中结合标题与 Markdown 章节排序，合并仅在普通段落空行、换行格式和行尾空白上有差异的副本。`--explain` 逐条标注字面匹配位置（JSON 的 `matches`），不代表模型置信度。用 `--exact` 查看原始严格匹配，或指定 `-space` 确认来源。`go test ./internal/store -run TestManualRetrieval -count=1 -v` 会把中英文手册载入临时库，比较 12 个问题的前五命中数和平均倒数排名，全程离线。

### 增量同步与查重

每个目标空间保存一份同步计划，按需执行。变更生成待审草稿，源文件删除后保留原笔记。


```sh
dk import ./docs -space web --sync
dk sync -space web --dry-run
dk sync -space web
dk sync --global --dry-run
dk duplicates --global --json
```

在所选范围内按正文原始字节分组，默认检查全局已发布笔记。仅列出 ID、标题和来源，不合并或删除。

### Agent 任务记忆

用 `bash skills/install.sh codex /path/to/project` 安装共享技能，Claude Code 将 `codex` 替换为 `claude`。项目指令模板、MCP 与引用核验见[任务记忆指南](docs/agents.md)。

### DevFlow 任务记忆

[SDK 适配示例](examples/devflow/memory.go)跨指定空间读取已审核的任务引用，向选定的单个空间提交草稿。执行 `go test ./examples/devflow -run TestTaskMemory -v` 离线验证。

### 对比本地检索模式

基线脚本同时运行 `keyword`（基础 BM25）和 `guided`（本地 CLI 排序）。`--docs` 在临时库离线评测中英文手册，禁止远程调用。指定 `--compare` 和 JSON 输出时自动生成同名 Markdown 报告，请使用新文件名。质量检查覆盖 Recall、MRR 和 Top1，追加 `--max-p95-increase 25` 可限制 P95 增幅不超过 25%。旧报告没有 Guided 时只对比共有模式。手册内容变化后需重新建立基线。

```sh
./scripts/benchmark.sh --docs --k 5 --output manuals.json
./scripts/benchmark.sh --docs --k 5 --compare manuals.json --check-regression --output manuals-next.json
```

## 按需重排和查询缓存

`--auto` 在有已授权文档向量时允许外发查询做向量化。关键词与向量首选相同，或获得重排授权的候选少于两篇时跳过重排。其他情况下可发送查询和获准片段。通过 `mode` 与 `warnings` 检查降级。普通搜索保持离线。

`--cache` 需配合向量、混合、重排或自动模式显式启用。在 index.sqlite 中保存查询摘要哈希与向量，按端点、模型、维度和所选空间隔离。哈希和向量也应妥善保护。有效期 24 小时，使用时清理过期项，全库至多 1,024 条。每次检索重新检查授权。基线脚本的查询复用机制独立。

```sh
dk search "SQLite" -space web --auto --cache --explain
dk stats --cache
dk stats --usage --embed-price 1 --rerank-price 2
dk cache clear
```

`dk stats --cache` 汇总有效条目及上次清理后的命中率。`dk cache clear` 清除全库查询向量与命中计数，保留文档向量。`--usage` 显示自启用计时以来的接口平均耗时。示例价格为同币种每百万 token 的假设单价。按接口类型汇总全部模型已报告的正用量估算，null 表示未定价或未知，实际费用请核对账单。

### Agent 接入验收

构建后执行 `python3 scripts/agent-check.py`，在临时库验收 MCP 跨会话流程。追加 `--clients codex claude` 可检查已安装客户端的连接。详见[验收和排障](docs/agents.md#agent-接入验收)。
