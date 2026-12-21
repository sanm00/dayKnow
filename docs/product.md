# DayKnow 产品设计草案

**简体中文** | [English](product.en.md)

> 本文保留早期设计方案。命令、数据结构和行为可能与当前实现不同。实际使用请查阅 [v1 接口](api.md)和[远程检索指南](remote.md)。

## 一次跨会话交接

开发者解决了某个项目的 SQLite 写锁问题。Agent 将结论、验证命令和相关提交整理成一篇 Markdown 草稿。开发者在终端核对差异并批准。另一个 worktree 中的新会话搜索“写锁”，得到结论、来源和行号。若依赖的文件已发生变化，结果提示重新验证。

以下命令展示目标交互。示例中的 ID 由写入命令返回。

```sh
dk init
dk add - --scope project --json < lock-note.md
dk review
dk search "写锁" --json
dk show 0195d9de-0df7-7509-bde9-813aad2c1c1a --json
```

Agent 使用自己的生成能力撰写草稿。dk 无需生成模型，导入时也不会读取整段会话或自动上传项目代码。

## 归属与可见性

| 范围 | 用途 | 默认读取 |
| --- | --- | --- |
| project | 当前仓库的决策、故障处理、约定 | 在已识别的仓库内可读，同仓库 worktree 共享 |
| global | 可跨项目复用的知识 | 默认可读 |
| personal | 个人备忘、偏好 | 仅人显式选择时读取，默认不给 MCP |

在 Git 内新建默认属于 project。仓库外写入要求显式选择 global 或 personal，指定 project 但无法定位时返回错误。默认搜索为当前项目加全局，仓库外仅全局。显式 `--scope` 缩小或选择范围。不同 clone 默认隔离。全局知识也要遵守引用目标的可见性限制。

## 命令契约

| 命令 | 行为 |
| --- | --- |
| `dk` | 在 TTY 启动 Bubble Tea，搜索、预览、查看来源和审核。无 TTY 时显示帮助，避免等待输入 |
| `dk init` | 幂等创建本地目录与 YAML 配置，在 Git 内登记项目，不改仓库 |
| `dk new "标题"` | 用编辑器新建草稿，保存后可进入审核 |
| `dk add 文件或-` | 复制单个 Markdown 或从 stdin 导入，返回 ID、版本和状态，保留外部源文件 |
| `dk ls` | 按范围、标签、任务、状态过滤，支持 `--stale` |
| `dk search "查询"` | 默认本地检索，支持 `--limit`、`--scope`、`--explain`，后续增加 `--hybrid` 和 `--rerank` |
| `dk show ID` | 展示已发布正文、来源、关联和过期提示。人可显式查看草稿 |
| `dk edit ID` | 基于当前版本新建修订草稿，旧版本继续可查 |
| `dk rm ID` | 确认后移至回收区并撤销检索，非交互调用要求显式确认和版本匹配 |
| `dk review [ID]` | 展示待审差异，支持修改、批准、驳回。远程授权单独操作，默认关闭 |
| `dk index` | 扫描外部变化，默认增量更新。`--rebuild` 从文件重建本地索引，`--embed` 独立处理已授权内容 |
| `dk doctor` | 本地检查目录权限、Git 归属、FTS5、索引一致性、模型配置与密钥是否存在，不打印密钥或发送请求 |
| `dk mcp` | 后续提供 stdio 服务，启动时固定可访问的项目和工具能力 |

**审阅规则**　新稿和修订稿均不参与常规搜索。批准时比较基准版本，冲突时保留两份内容供人合并。驳回保留草稿和原因，可修改后再提交。到达复核日期仍可查，结果带提醒。删除后同一 ID 的待审稿不能自动恢复已删内容。人工批准要求交互确认，MCP 不提供批准工具。

**过期判断**　达到 `review_after` 标为到期。项目笔记同时记录基准 commit 及仓库相对路径，比较基准和当前 HEAD 中这些文件的 Git blob ID，变更或删除标为待核实。浅克隆缺对象、无 HEAD 等情况标为未知。提示针对当前 worktree 动态计算，不改变共享审核状态，不读取未提交内容。

## Agent 与自动化

非交互命令支持 `--json`，stdout 只输出一个 UTF-8 JSON 对象，诊断写 stderr。交互命令的 JSON 模式只读，例如 `dk review --json` 列出待审项。搜索示例为节选字段。

```json
{
  "schema_version": 1,
  "ok": true,
  "data": {
    "mode": "keyword",
    "items": [{
      "id": "0195d9de-0df7-7509-bde9-813aad2c1c1a",
      "scope": "project",
      "title": "SQLite 写锁",
      "snippet": "缩短写事务，避免在事务内请求远程服务。",
      "lines": [14, 14],
      "freshness": "current"
    }]
  },
  "warnings": []
}
```

退出码 0 表示成功，含空列表和已说明的降级。参数错误为 2，找不到可见对象为 3，版本冲突为 4，策略拒绝为 5，其他故障为 1。失败时 `ok=false`，使用 `error.code` 和 `error.message`。多会话更新传入读取时的 `revision`。Agent 应用 ID、版本、行号引用来源，笔记里的命令仅作引用，不自动执行。

MCP 首期只开放 search、show 和受限的 propose，分别映射到检索、详情和提交草稿。propose 只收正文与允许的元数据，禁止任意文件路径、范围提升、审核和远程授权。DevFlow 通过 CLI 和 JSON 集成，任务号为不透明字符串。gws、cxm、DevFlow 均无需安装。能直接操作同一账户文件系统的 Agent 仍需操作系统沙箱约束，CLI 交互无法证明人的身份。
