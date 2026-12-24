# 写入审核策略复验

在 macOS arm64、Go 1.25.0 上使用临时知识库、合成笔记及公开文档。三个审核模式、CLI 与 MCP 回执、导入同步和旧版升级通过离线验收。[配置及使用说明](../docs/cli.md#写入审核策略)

## 审核行为

| 场景 | 实测结果 |
| --- | --- |
| 初始化及升级 | 新库及从 1.0.0 升级的库均默认使用 `smart`，已有显式设置优先，原配置逐字节不变，草稿在备份恢复后仍可见 |
| 普通写入 | `smart` 下直接发布，`review_required=false`，`next_action=none`，MCP 进程重开后可读 |
| 风险写入 | 指定标签、受保护标签、模拟凭据、同标题的冲突正文、Agent 修改人工版本均进入待审。未批准的修订不会替换当前版本 |
| 切换策略 | 运行中的 MCP 在下次提交时应用新配置。`manual` 留待人工确认，`auto` 可发布带风险标签的内容。切换不补发旧草稿 |
| 导入同步 | 输入文件声明的审核模式无效。显式允许重复导入时，相同标题和正文可通过。同批次改名后可以复用旧标题 |
| 版本与恢复 | 并发重试复用原回执，旧版本号不能覆盖新版本。恢复、回滚、篡改检查及关闭新历史快照均符合预期 |
| 权限 | MCP 不提供审批、删除、策略修改、回滚或外发授权工具。客户端自己的工具调用确认仍然适用 |

## 自动向量化与知识维护复验

在临时空间连续提交新笔记、保留全文的补充、重复内容、同一配置键的不同值。CLI 依次返回 `created`、`updated`、`duplicate` 和待审的 `title_conflict`。最后保留一篇已发布笔记、一条全文索引和一篇冲突草稿。远程关闭时两类模型请求均为零。

- 使用模拟 Embedding 响应验证分块复用、审核发布、导入同步、失败重试与用量记录。取消空间授权后重新授权，旧任务不再发送，旧请求的返回结果也不会写回。
- 模拟持续失败时仍能命中全文索引，`stats --vectors` 区分失败与未完成分块。补齐后失败数归零。异步任务在进程内运行，异常退出需用 `dk index -space NAME --embed` 恢复。
- MCP 握手按读写权限提供 `instructions`。验证重复提交、追加修订、过期版本和冲突草稿，已发布版本可跨进程检索。下方的真实会话验收覆盖用户明确要求保存的情况。客户端能否主动判断何时保存仍未验证。
- 复测命令为 `go test -count=1 ./internal/store -run 'Automatic|SmartProposal|SmartMatch|ConflictingAppend'` 和 `python3 scripts/agent-check.py --clients codex`。

## 离线检索复验

按 [v1.2.0 正式版](https://github.com/sanm00/dayKnow/releases/tag/v1.2.0)的文档复测，使用原有题组和门槛。Benchmark v7 合成题、检索路由与下表八组文档检索共十份报告全部通过。章节命中按 Section@10 统计。[发布流水线](https://github.com/sanm00/dayKnow/actions/runs/51520953337)同时验证了 Linux 和 macOS 安装包及旧版升级。

| 题组 | Top1 | Recall@10 | Section@10 |
| --- | ---: | ---: | ---: |
| guided-dev | 89.29% | 100.00% | 94.64% |
| guided-accept | 90.00% | 100.00% | 98.75% |
| guided-verify | 90.00% | 100.00% | 100.00% |
| smart-dev | 91.07% | 100.00% | 94.64% |
| smart-accept | 96.25% | 100.00% | 98.75% |
| smart-verify | 92.50% | 100.00% | 100.00% |
| cobra-original | 95.00% | 100.00% | 90.00% |
| cobra-unique | 100.00% | 100.00% | 100.00% |

## 配置示例与上下文预算

[示例配置](../examples/config.yaml)在临时库加载成功。审核、向量化、搜索和 Agent 检索均为 `smart`，自动重排开启，远程服务关闭。长文本测试中，CLI 默认在 1500 字符处截断，放宽字符预算后在 2000 个估算 token 处截断。MCP 默认在 400 处截断，传入 `tokens=630` 后在 630 处截断。

## Agent 接入验收

通过 [接入检查](../scripts/agent-check.py) 在临时用户目录和独立知识库中验证，未修改日常客户端设置。

| 范围 | 实测结果 |
| --- | --- |
| 标准 MCP stdio | 分别按中英文 README 的 JSON 示例和接入指南的 TOML 示例启动服务，均完成握手并列出工具 |
| 工具权限 | 单个命名空间开放五个查询工具和两个提交工具。指定 `--read-only`、仅用默认库或跨空间读取时只开放五个查询工具 |
| 跨进程共享 | 在命名空间 `dayknow` 提交合成笔记，用相同知识库和空间重启只读进程，核对 ID、版本与正文。其他空间查不到该任务 |
| 客户端 | 在临时目录用 `codex mcp add` 注册服务，Codex CLI 0.179.0 的 app-server 成功列出 `get_context` |

在仓库根目录执行 `make build`、`python3 scripts/agent-check.py`。本机有 Codex 时可追加 `--clients codex` 检查工具发现。详见[接入指南](../docs/agents.md#mcp-stdio)。

### 1.2.0 候选版真实 Codex 跨会话验收

在[演练提交](https://github.com/sanm00/dayKnow/commit/ea3961af95bae5c63b750f83725b5a834121523a)上，使用 Codex CLI 0.179.0 启动两次独立的临时会话，各用一个空工作目录。两个会话通过 MCP stdio 访问同一个临时知识库和命名空间。DayKnow 关闭远程检索与向量化，仅向 Codex 提供合成测试数据。

1. 第一次会话先调用 `search_knowledge` 确认无重复，再调用 `propose_knowledge` 保存带随机标记的笔记。客户端只为本次测试开放这一项写工具。`smart` 返回 `created`、`published`、`review_required=false`。
2. 第二次会话以 `--read-only` 启动新的 MCP 进程。问题仅给出标题和待查字段，未提供标记、ID 或修订号。会话调用 `get_context` 定位引用，再用 `get_knowledge` 核实原文，正确返回标记和完整 ID。
3. 写入回执、引用及读取结果的 ID 和修订号一致，读回正文与写入内容一致。临时库的 Embedding 和 Rerank 请求数均为零。此项验证与服务商账单核对分开执行。
