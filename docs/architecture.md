# DayKnow 技术架构草案

**简体中文** | [English](architecture.en.md)

> 本文保留早期设计方案。命令、数据结构和行为可能与当前实现不同。实际使用请查阅 [v1 接口](api.md)和[远程检索指南](remote.md)。

## 边界与存储

单个 Go 程序，CLI 用 Cobra，TUI 用 Bubble Tea 和 Glamour，MCP 使用 stdio。三种入口共用应用服务，服务统一检查范围、审核状态和授权。核心接口分为 ProjectResolver、NoteStore、Index、Embedder 和 Reranker。Markdown 解析优先评估 goldmark，SQLite 优先验证纯 Go 的 modernc.org/sqlite，先在目标平台实测 FTS5、并发和打包体积再锁定版本。默认无需守护进程。

```text
~/.dayknow/
  config.yaml
  spaces.json
  sync/<owner>.json
  notes/{global,personal,project-<key>}/
  drafts/<owner>/
  trash/<owner>/
  decisions/<owner>.json
  deleting/<owner>/
  approvals/<owner>/
  grants/<owner>/
  index.sqlite
```

文档归档沿用磁盘目录 `trash`，旧数据原地可读。替代与复核记录保存在 `decisions`，永久删除期间审核凭据暂存于 `deleting`。三者均随整库备份保存。

目录权限 0700，文件 0600。Markdown 保存正文及元数据，审核摘要和外发授权保存在独立的本地策略文件中。备份需包含这些文件，SQLite 可丢弃。授权文件缺失时禁止外发，已发布文件的审核摘要缺失时需重新确认。

`spaces.json` 保存名称、归档状态和稳定目录标识的映射。首次写入时，普通 `-space` 名称默认映射为 `project-name-` 加名称的 SHA-256 摘要。仅显式指定 Git 路径时，才按旧版规则从规范化的 Git 公共目录计算标识。合并查询先按选定的归属过滤，再限制结果数量。写入只能选择一个目标。

1.5.0 在本机 `bindings.json` 保存项目标识与稳定空间 ID 的映射。CLI 单篇新增选择已登记的项目。笔记元数据中的 `owner` 表示用户或 Agent 归属。SQLite 内部同名字段仍是存储位置标识。

### 受管 Markdown 示例

```markdown
---
id: 0195d9de-0df7-7509-bde9-813aad2c1c1a
title: SQLite 写锁
tags: [sqlite, 并发]
author_kind: agent
review_after: "2027-06-30"
task: DEV-42
commit: "0123456789abcdef0123456789abcdef01234567"
files: [internal/index/store.go]
related: []
---

## 处理方式
缩短写事务，避免在事务内请求远程服务。
```

示例 commit 为占位值。ID 由 dk 生成，路径决定范围，正文中的字段不能授予权限。版本为文件原始字节的 SHA-256。草稿额外记录来源、基准版本、驳回原因。显式 related 保存稳定 ID，普通 Markdown 相对链接在同一范围内解析，未解析项保留原文。仅对可见目标展示反向引用。

### 写入与恢复

1. 以库级文件锁串行化写入。编辑器交互、远程请求在锁外完成。提交时重读并比较版本，拒绝重复 ID、路径逃逸和符号链接。
2. 草稿写入独立目录。批准时同目录临时文件写完同步后原子改名，更新 grants.yaml 中按范围、ID、版本绑定的审核摘要，最后事务更新 SQLite。旧版外发授权不继承。删除先移出发布目录。
3. 跨文件和数据库无需假设原子提交。中断后按磁盘重扫，摘要不匹配的内容待复核。返回结果和外发前核验文件与版本，拒绝已删除、变更或不可见的旧命中。外部编辑通过 `dk index` 发现，重建不会自动批准或联网。
4. SQLite 开启 WAL、外键和有限 busy timeout。增量扫描按内容摘要和解析版本跳过未变化项，只在范围完整扫描成功后清理消失项。解析失败隔离并报告。重建在写锁下用事务重新生成派生表，失败回滚。

## 索引与检索

| 派生表 | 关键字段与约束 |
| --- | --- |
| notes | id 主键，scope、project_id、path、revision、title、review_after、parser_version |
| chunks | rowid，note_id、ordinal、heading、start_line、end_line、input_hash，文档内序号唯一 |
| chunks_fts | 与 chunks 共用 rowid，列为 title、tags、body、han_pairs、han_chars，事务中同步增删 |
| links | source_id、kind、target，支持任务、文件、commit、笔记和反向查询 |
| vectors | space_id、input_hash 联合主键，维度、float32 BLOB。经已授权的 chunk 映射读取 |

**分块**　按标题层级、段落、列表和围栏划分，优先保持完整结构。初始预算每块 800 个 Unicode 码点，最多重叠 80 个码点，超长代码优先按行切，单行过长按码点推进。行号基于含 front matter 的原文件，从 1 起算，闭区间。标题路径随块保留。远程输入另受模型 token 上限约束，不能由字符数推断。

**关键词**　索引和查询共用 Unicode 规范化与大小写处理。保留英文标识符及拆词。连续汉字生成有序双字和单字列，不同文本段插入边界词。多字用双字短语，单字只查单字列。中英片段间用 AND，参数绑定并转义 FTS 表达式，不直接接受 MATCH 语法。BM25 按列初始权重 5、3、1、1、1，升序取优。原文用于显示，避免把分词结果当摘要。

**混合检索**　以下常数为待测初值。

1. 先确定可见的已审核文档集。FTS 和向量都在截断前应用范围与版本过滤。每路每篇只保留最佳块，再各取 max(20, 4×limit) 篇，避免长文档挤占名额。
2. 向量路按当前空间流式读取候选向量，校验维度、有限值和非零范数，按余弦相似度降序。只在最终取摘要时加载原文。先测精确扫描，在数据量使延迟不可接受时再比较 sqlite-vec 与其他索引。
3. 每篇按各路从 1 开始的排名累加 `1/(60+rank)`，缺席贡献 0。同分依次比较关键词名次和 ID。仅关键词时保留 BM25 顺序。`--explain` 给出各路名次、代表块与降级原因。
4. 可选重排只对前 20 篇中获授权的代表块排序，在原有获授权位置回填，其余位置固定。响应索引缺失、越界、重复或超时则完整保留融合顺序。查询向量失败退回关键词，重排失败不丢已有结果。

## 远程调用与隐私

本地原文与 Agent 脱敏内容分别写入 `docs` 和 `agent_docs`。审核凭据始终校验原始 Markdown。扫描结果只记录修订、规则版本、字段、类型和位置。文件写入失败时回滚本次草稿扫描记录。读取重新计算脱敏文本，先完成字段脱敏再截断或分块。关联用已校验的元数据判断。详见[自动脱敏](remote.md#自动脱敏)。

```yaml
remote:
  enabled: false
  base_url: https://api.moark.com/v1
  api_key_env: MOARK_API_KEY
  embedding: Qwen3-Embedding-4B
  rerank: Qwen3-Reranker-4B
  timeout_seconds: 5
```

- 仅从用户配置读取 HTTPS 目标，不信任仓库配置，禁止跨目标重定向。请求优先读取非空环境变量，否则读取本库与服务地址和变量名匹配的 auth.json，不记录正文、查询、向量或凭据。默认离线，密钥存在不会开启网络。
- 人在审核界面预览实际外发字段，分别授权 embedding 和 rerank，绑定目标、模型、用途、范围和笔记版本。禁止发送草稿、关联文件内容和未授权元数据。查询本身也可能敏感，`--hybrid` 显式允许向量化本次查询，`--rerank` 另行允许将查询用于重排。MCP 默认只走本地。
- 请求发送前再次核对授权，撤销后停止新请求并解除向量映射，清理无引用缓存。已发送内容无法本地撤回。响应落库前再次检查版本。空间键包括 provider、规范化 base URL、模型及修订、维度、预处理与分块版本，输入哈希覆盖实际嵌入文本。不同空间禁止混查，即便维度相同。缓存命中不替代权限检查。
- 未启用、缺密钥、无可用向量、超时、限流或响应异常均返回明确 warning。索引批次部分失败可按缺失输入续跑。明确请求建向量却失败时报告失败数量并以非零退出，本地索引仍可用。
- [Moark 官方文档](https://moark.com/docs/openapi/v1)在本次环境访问返回 403。以上模型名与地址来自项目约定。接入前需核实模型 ID、认证、嵌入批量上限、维度、重排端点和返回索引格式。OpenAI 兼容性不能推导出重排协议。先用模拟服务检查请求白名单和故障降级，再用授权的合成文本联调。

## 开发顺序与验收

| 阶段 | 交付与通过条件 |
| --- | --- |
| P0 工具链 | 当前云机的 /usr/bin/go 是围棋程序。安装并校验官方 Go 工具链，确认 go version 与 go env GOROOT。macOS、Linux 验证纯 Go SQLite 建 FTS5 表、写入、重开和查询 |
| P1 离线 CLI | init、add、review、ls、show、index、search、doctor 和 JSON。两个 worktree 共享，独立 clone 隔离，草稿与个人知识不泄漏。删除 SQLite 重建后相同查询返回相同 ID 与行号。断网通过中文实验 |
| P2 人机协作 | new、edit、rm、TUI、过期检测、MCP。并发审核冲突不覆盖，外部篡改不能自动发布，MCP 无法批准，旧版本引用可检测失效 |
| P3 混合检索 | 模拟服务验证零未授权请求、撤销、缓存命中、同维模型切换、429 和超时。固定中文、英文、混合代码及同义改写标注集，比较 BM25、RRF、重排的 Recall@10、MRR@10、p95 和外发量，再决定默认参数 |

第一项开发任务是打通 P0 和 P1 的最小路径，从 stdin 导入一篇中文草稿，批准后跨进程查到原文，删库重建后结果一致。首版不引入常驻服务、云同步、自动生成结论或跨项目图遍历。
