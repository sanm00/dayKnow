# DayKnow 知识管理与命令设计提案

**本文是下一主版本的管理设计提案。** v1.4.0 已实现扫描与脱敏、有限规则的冲突检测、替代与复核、统一 CLI 查询范围、归档和文档永久删除。下表仍含未实现的提案。v1.4.0 的实际命令和工具名见 [CLI 手册](cli.md) 和 [MCP 接入指南](agents.md)。第 7 节列出迁移对照。

## 1. 全局命令和文档操作直接写，其他资源先写资源名

| 操作对象 | 语法 | 示例 |
| --- | --- | --- |
| 全局命令 | `dk 命令 [选项]` | `dk init`、`dk status`、`dk doctor` |
| 文档 | `dk 动作 [参数] [选项]` | `dk search "go" -s dayknow` |
| 其他资源 | `dk 资源 动作 [参数] [选项]` | `dk space search "go"` |

`dk search "go" --space dayknow` 在 dayknow 空间内检索文档，返回匹配的文档。`dk space search "go"` 只匹配可见的活动空间名称，返回空间列表，不读取文档正文。

| 操作 | 文档 | 空间 |
| --- | --- | --- |
| 创建 | `dk create "重试策略" -s pay` | `dk space create pay` |
| 列表 | `dk list` | `dk space list` |
| 搜索 | `dk search "go"` | `dk space search "go"` |
| 查看 | `dk get ID` | `dk space get pay` |
| 改名 | `dk rename ID "新标题"` | `dk space rename pay billing` |
| 归档 | `dk archive ID` | `dk space archive pay` |
| 列出已归档 | `dk list --archived` | `dk space list --archived` |
| 取消归档 | `dk unarchive ID` | `dk space unarchive pay` |
| 永久删除 | `dk delete ID` | 不开放 |

文档 ID 来自 `dk list`，空间名使用 `dk space list` 返回的选择值。文档改名按修订审核，空间改名按空间管理权限执行。直接输入 `dk` 时，交互终端进入管理界面，非交互终端显示帮助。

## 2. 命名和参数约定

- **全局命令保留在顶层。** 用 `dk init` 初始化知识库，`dk status` 查看运行状态和知识库概览，`dk doctor` 诊断存储与配置问题。顶层命令只简化调用方式，原有作用范围和权限保持不变。
- **资源决定操作对象。** 文档省略资源名。其他资源使用单数名词，如 `dk tag list`、`dk index rebuild -s pay`、`dk review list`。省略资源动作时显示该组帮助，不执行变更。每个操作只保留一种正式拼写。
- **同一动作使用同一个词。** 创建用 `create`，列表用 `list`，读取单项用 `get`，检索用 `search`。`edit` 修改文档内容，`rename` 修改名称，`unarchive` 取消归档，`rollback` 回滚文档版本，`restore` 还原备份。
- **空间范围用 `--space NAME` 或 `-s NAME`。** `dk list -s pay` 列出 pay 内的文档。`dk archive ID -s pay` 只归档该空间内的指定文档。`dk space archive pay` 归档整个空间。`dk space` 下的命令直接接收空间名或查询串，不接收空间范围选项。文档列表和搜索不接受额外的位置参数来指定空间。
- **固定参数按顺序写。** 改名先写原目标再写新名称，移动或复制先写文档 ID 再写目标空间。`dk move ID billing -s pay` 将 pay 中的文档移到 billing。文件输入用 `--file PATH` 或 `--file -`，交互创建和编辑文档可打开编辑器。
- **选项含义固定。** `--archived` 只列已归档对象，`--status` 筛选审核状态，`--kind` 筛选类别，`--mode` 选择检索模式，`--if-revision` 校验当前版本，`--dry-run` 预览，`--json` 输出结构化结果。帮助、补全和交互界面沿用相同用词。

## 3. 能力清单与命令示例

下列命令都采用目标语法。“已有”描述 v1.3.0 的底层能力。查询示例使用 pay 作为项目空间，ID、REV 等占位符在使用时替换为真实值。

### 3.1 日常使用与整理

| 任务 | 目标命令 | 已有能力及待补项 |
| --- | --- | --- |
| 更新正文 | `dk edit ID --file retry.md` | 支持 Markdown、标签、类型、任务、置顶、复核日期。补齐模板和批量预览 |
| 搜索候选 | `dk search "回调重试" -s pay` | 已有关键词、向量、混合检索和重排。补齐命中依据和风险提示 |
| 获取任务上下文 | `dk context get "回调重试" -s pay` | 已有预算和引用。统一检索范围并补齐冲突过滤 |
| 查看引用 | `dk link list ID` | 已有引用与反向链接。补齐明确的替代关系 |
| 查看历史、比较版本 | `dk revision list ID`、`dk diff ID REV1 REV2` | 已有快照。补齐差异和修订依据 |
| 移动、复制 | `dk move ID billing`、`dk copy ID billing` | 补齐跨空间迁移和引用影响检查 |
| 搜索空间 | `dk space search "pay"` | 新增按名称查找空间，沿用空间列表的可见性和归档筛选规则 |
| 认领空间 | `dk space claim pay` | 已有认领。明确可读、可写、可管理的区别 |
| 整理标签 | `dk tag list`、`dk tag rename OLD NEW -s pay`、`dk tag merge OLD NEW -s pay` | 已有筛选与统计。补齐合并前预览和别名处理 |
| 一次性导入、导出 | `dk import PATH -s pay`、`dk export DIR -s pay` | 已有 Markdown 导入和已发布内容导出。明确影响范围 |
| 登记、查看来源 | `dk source create PATH -s pay`、`dk source list -s pay`、`dk source get ID` | 已有按空间保存的同步计划。补齐来源标识和状态 |
| 同步、解除跟踪 | `dk source sync -s pay`、`dk source detach ID` | 已有增量导入、缺失报告。解除跟踪保留文档 |

### 3.2 审核、维护与接入

| 任务 | 目标命令 | 已有能力及待补项 |
| --- | --- | --- |
| 初始化、查看概览 | `dk init`、`dk status` | 已有初始化和知识库概览 |
| 查看待审修订 | `dk review list`、`dk review get ID` | 已有草稿和 smart 审核。补齐触发原因与差异 |
| 人工审批 | `dk review approve ID --if-revision REV`、`dk review reject ID --if-revision REV` | 已有批准和驳回。按指定修订处理 |
| 内容复核 | `dk issue list`、`dk issue list --kind missing`、`dk verify ID` | 已有到期、重复检测。补齐来源缺失、冲突、已替代和复核记录 |
| 索引状态、增量更新、重建 | `dk index get -s pay`、`dk index update -s pay`、`dk index rebuild -s pay` | 已有全文索引。明确列出本地工作 |
| 向量化、重试 | `dk index embed -s pay`、`dk index retry -s pay` | 已有授权向量化和失败重试。展示远程调用与失败原因 |
| 统计、诊断 | `dk report get --kind usage`、`dk doctor` | 已有用量、分类统计和存储诊断。区分检索命中和实际引用，默认不留查询原文 |
| 备份、校验、还原 | `dk backup create DIR`、`dk backup verify PATH`、`dk backup restore PATH DIR` | 已有全库备份和还原到新目录。补齐独立校验和恢复演练 |
| 配置 | `dk config list`、`dk config get KEY`、`dk config set KEY VALUE` | 已有配置读写。显示生效来源 |
| 授权 | `dk access list`、`dk access grant ID --kind embed`、`dk access revoke ID --kind embed` | 已有向量化和重排授权。补齐授权范围及变更审计 |
| 清理缓存 | `dk cache clear` | 清理查询缓存，保留文档向量 |
| 启动 MCP | `dk mcp serve`、`dk mcp serve -s pay --read-only` | 已有统一入口和受限连接。沿用权限边界 |
| 帮助与补全 | `dk archive --help`、`dk completion generate zsh` | 按动作列出可用对象和选项 |

以一篇来源缺失、索引完好的文档为例，`dk get ID` 显示它仍在库中，`dk issue list` 提醒复核，`dk doctor` 仍可能通过。`dk review list` 只列出等待审批的修订。

## 4. 统一范围和默认值

- **查询**。Hub、CLI 列表、搜索及上下文默认读取同一授权范围内的默认库和活动命名空间。固定连接不得扩大范围。显式 `--space pay` 覆盖默认范围，查询允许重复指定。默认范围相同不代表结果相同，`dk context get QUERY` 还要按有效性和预算筛选。
- **项目优先**。未限定范围时，如果明确知道项目，可用 `--prefer-space pay` 提升项目证据，再考虑通用知识。它只影响排序。`--space pay` 是硬限制，零命中时不能自动跨空间补查。不同项目结论不能仅按相似度相互替代。
- **创建文档**。每次只写一个已存在且可写的空间。交互时目标不明确就选择，非交互返回 `space_required`。默认库显式选择 `--space default`。MCP 照抄 `list_space` 返回的选择值。拼错名称不建空间。当前用户要求创建前先询问。
- **默认库与 common**。默认库是内置存储，不能改名或归档。common 是用户约定的普通共享空间，不是默认库别名。项目专属知识留在项目空间，通用经验经确认适用后才放入 common。
- **修订**。按原空间、ID 和版本更新。只允许人在终端用唯一短 ID 选中后核对。脚本与 Agent 用完整 ID，变更已有内容时提供所读版本。空间版本和文档版本不能混用。改名、归档、重名或版本冲突后重新读取，不自动换目标重试。
- **维护**。全局查询不等于全局变更。索引、同步、批量整理等操作显式指定目标，支持多空间的操作才接受 `--global`。批量变更先 `--dry-run`，执行时逐项复核版本，逐项报告成功和失败。
- **隐私和费用**。个人空间始终从 MCP 排除。搜索模式统一到 `--mode`，保留本地关键词选项。检索范围扩大不得自动扩大外发权限。明确显示实际检索模式、降级原因和是否发生远程调用。发布后的自动向量化继续服从独立授权。预览不写入、不调用模型。

## 5. 知识应该在什么时候被使用

一篇文档的四个维度分开表达。审核中的新修订可以与已发布旧版本共存。

| 维度 | 取值示例 | 作用 |
| --- | --- | --- |
| 修订审核 | `draft / published / rejected` | 只有已发布版本可供正常检索 |
| 存放状态 | `active / archived` | 归档保留原 ID 和历史，永久删除后无法通过取消归档恢复 |
| 证据与风险 | `freshness` 及 `issues[]` | 可同时存在到期、来源缺失、冲突等问题，不互相覆盖 |
| 敏感信息 | `sensitivity` | 每个修订单独记录扫描状态、是否命中、类型与位置，决定哪些片段需要脱敏 |

**搜索用于发现，上下文用于引用。** 普通搜索展示可见的已发布记录并显示风险。默认上下文跳过到期、已确认来源缺失、已被替代和存在未解决实质冲突的结论。给出过滤数量、原因和复核入口。禁止泄露无权查看的文档或计数。仅有相似性时只能提示候选，不能自动判定事实冲突。

**复核要能完成。** `dk issue list --kind missing` 找出缺失项。可重连来源、转为独立维护的文档，或由人归档。同步失败、网络盘未挂载与成功扫描后确认单文件缺失分开处理。来源恢复时校验内容版本，不能仅凭路径重现就标为有效。到期文档可通过 `dk verify ID` 记录依据及下次复核日期，不能借此直接清除冲突。

**归档可撤销，删除即永久删除。** 单篇文档只在正常和已归档两种状态之间切换。归档保留正文和历史，不自动清理。日常列表、搜索、任务上下文和 Agent 按 ID 读取都排除已归档文档。人可以从归档列表核对原文，再决定取消归档或永久删除。

只有已归档的单篇文档可以删除。对正常文档执行删除时返回 `archive_required`，不自动归档或继续删除。确认前展示文档标题、完整 ID、所在空间、受影响的历史版本与引用，以及同步可能重新导入原文件的风险。人工确认后，执行时再次核对归档状态和版本。

空间归档只停用整个空间，不改变单篇文档的状态，也不满足单篇永久删除的前提。取消空间归档时，已归档的文档仍保持归档。

| 目的 | 建议操作 | 结果 |
| --- | --- | --- |
| 归档文档 | `dk archive ID` | 清理活跃索引、向量并撤销该文档外发权限 |
| 查看已归档文档 | `dk list --archived` | 列出标题、ID、所在空间和归档时间 |
| 取消文档归档 | `dk unarchive ID` | 恢复到原空间，重新检查来源及有效性，按审核状态重建索引，不恢复已撤销的外发权限 |
| 归档空间 | `dk space archive NAME` | 整个空间退出活动范围，保留每篇文档的状态 |
| 取消空间归档 | `dk space unarchive NAME` | 空间重新启用，已归档的文档仍不可检索 |
| 回滚版本 | `dk rollback ID OLD --if-revision REV` | 基于旧内容创建一条新修订，按审核策略处理 |
| 永久删除 | `dk delete ID` | 人工确认后删除已归档文档及其版本历史。已有备份和外部原文件仍可能留存 |
| 还原备份 | `dk backup restore BACKUP DIR` | 仅还原到新目录，不覆盖运行库 |

跨空间移动保留知识身份，复制产生新 ID。两者须预览目标可见范围、历史敏感内容、引用和授权影响。目标不得继承原空间外发授权。历史、待审修订或来源映射无法安全处理时阻止操作。永久删除需可重试清理受管正文、历史、索引、向量和关联记录，不能宣称已物理抹除全部副本。

### 5.1 每次写入扫描，按接收方脱敏

**本地保留原文。** 每次新增或修改都在本地扫描最终内容，覆盖 CLI、MCP、SDK、导入、同步、自动追加和版本回滚。扫描结果由服务生成，不能通过提交字段或增删标签伪造。审核模式只决定是否发布，`auto` 和人工批准均不免除扫描与脱敏。`review.detect_sensitive` 只控制命中是否触发 smart 审核。

例如正文为 `联系人：dev@example.invalid，周一值班。`，本地查看该修订时可见以下记录。

```json
{
  "sensitivity": {
    "revision": "REV",
    "rules_version": "2",
    "status": "complete",
    "has_sensitive": true,
    "findings": [
      {"type": "email", "field": "content", "start": 4, "end": 23}
    ]
  }
}
```

每处命中记录字段、类型和位置。位置按该字段原文的 Unicode 码点从零计数，包含起点、不含终点。列表字段标明元素下标。扫描标题、正文和会随文档返回的用户填写字段，包含标签、任务、文件路径等。命中记录和日志不保存命中值。仅扫描成功且无命中时标记 `false`，扫描失败时不返回检测结果，不允许回退到原文。原文与扫描结果按空间、文档 ID 和修订绑定，待审新稿不影响已发布旧稿。

| 接收方 | 处理规则 |
| --- | --- |
| 获授权的本地用户 | 保留原文，可按类型和位置核对命中 |
| Agent 通过 MCP 读取 | 先检查空间和发布状态，再提供脱敏内容。示例返回 `联系人：[EMAIL]，周一值班。`，标记 `redacted=true`，不返回原文位置或原值 |
| 远程向量化、重排 | 仍需相应用途授权，显式禁止外发的标签继续生效。获准时只发送脱敏文本。敏感查询词继续走本地检索 |

**先脱敏，再截取。** 合并重叠区间并完整替换命中值。基于脱敏后的字段生成 Agent 可检索文本、标题、摘要、上下文、引用、链接和提交回执，以及远程分块和重排候选。错误消息不回显原文。不能只对截断后的片段做匹配。脱敏规则发生变化时，旧缓存和向量失效。

**异常处理。** 旧文档缺少记录、规则过期、位置无效或修订不匹配时，先在本地重新扫描。仍无法产生有效结果时，暂停该文档的 Agent 返回和远程发送，本地原文保留。首版拒绝 Agent 对已脱敏文档整篇回写，提示人工编辑，避免把占位符存成原文。

## 6. 人和 Agent 使用同一套执行结果

CLI、TUI 和 MCP 共用领域操作、权限检查和结果结构。CLI 默认输出中文摘要，`--json` 提供稳定字段。MCP 保留语义明确的独立工具，禁止开放任意命令执行入口。工具能力由服务端注册和校验，提示词用于引导。

### MCP 工具与 CLI 使用相同词汇

MCP 工具名用 `动作_单数对象`，参数和回执字段用小写下划线。目标工具名与 CLI 动作逐一对应。表中左列是现有工具名，右两列是提案。改名不增加权限，写入仍须经过审核策略。客户端迁移时同步修改工具白名单、提示词和示例，不能借工具改名绕过审批。

| v1.3.0 MCP | 目标 MCP | 对应 CLI |
| --- | --- | --- |
| `list_spaces` | `list_space` | `dk space list` |
| `create_space` | `create_space` | `dk space create NAME` |
| `rename_space` | `rename_space` | `dk space rename OLD NEW` |
| `archive_space` | `archive_space` | `dk space archive NAME` |
| `restore_space` | `unarchive_space` | `dk space unarchive NAME` |
| `list_knowledge` | `list_note` | `dk list` |
| `get_knowledge` | `get_note` | `dk get ID` |
| `search_knowledge` | `search_note` | `dk search QUERY` |
| `get_context` | `get_context` | `dk context get QUERY` |
| `get_links` | `list_link` | `dk link list ID` |
| `propose_knowledge` | `create_note` | `dk create -s pay --file FILE` |
| `propose_update` | `edit_note` | `dk edit ID --file FILE` |

空间名称搜索由 CLI 筛选可见空间列表。Agent 可在 `list_space` 返回的同一范围内按名称筛选，无需读取文档或增加工具。

### 权限和回执

| 权限 | 人工终端 | 完整 MCP 连接 |
| --- | --- | --- |
| 读取、核验、查看关系 | 允许 | 仅限授权空间，命中敏感信息按第 5.1 节脱敏 |
| 提交知识和修订 | 按审核策略 | 按审核策略，不能指定跳过审核 |
| 创建空间、改名、归档和取消归档 | 允许 | 使用现有四个空间工具，创建前按本机约定先询问，其余需用户明确要求 |
| 审批、单篇文档归档与取消归档、永久删除、跨空间迁移、权限授予、配置修改、备份还原 | 按操作确认 | 不开放 |
| 报告问题 | 可查看和处理 | 建议后续只开放反馈，不能自行裁定或清除风险 |

固定只读连接无写工具。禁止空间管理的连接不能借提交隐式建空间。需要强制人工确认时由客户端审批或服务端确认机制执行。独立终端权限仍需系统沙箱约束。

**回执示意**。CLI 的 JSON 信封与 MCP 的协议封装可以不同，业务字段含义保持一致。以下为拟议变更结果，示例 ID 仅用于说明。

```json
{
  "action": "created",
  "space": "pay",
  "id": "0123456789abcdef0123456789abcdef",
  "revision": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "status": "draft",
  "review_mode": "smart",
  "review_required": true,
  "review_reason": "title_conflict",
  "next_action": "await_human_review"
}
```

人看到「已保存为草稿，原因是同标题内容冲突。请在 pay 中审核。旧版仍可用」。Agent 只能在 `status=published` 时报告已发布。提交成功、是否需要审批、是否可引用、向量是否就绪分别判断。没有回执先查重，不盲目重发。

| 情况 | 机器可读结果 | 下一步 |
| --- | --- | --- |
| 没有匹配项 | 空列表、实际范围、筛选原因 | 核实查询和范围 |
| 同内容重试 | `action=duplicate`、原 ID 和状态 | 复用结果，不重复写 |
| 空间不存在或目标不明确 | `space_required` 或 `space_not_found` | 刷新可用空间，必要时询问 |
| 文档或空间版本已变化 | `revision_conflict` | 重读后重新判断 |
| 资源或动作不受支持 | `invalid_command` | 显示对应帮助，禁止回退到其他资源 |
| 空间范围缺值或使用了不支持的范围 | `invalid_scope` | 显示可用范围，禁止扩大查询范围 |
| 删除未归档的文档 | `archive_required` | 保持原状，提示先单独归档 |
| 权限不足 | `forbidden` | 停止，不改用其他工具绕过 |
| 批量部分失败 | 成功、失败、跳过数量和逐项原因 | 只复核失败项，命令返回非零 |

## 7. 迁移和验收

**敏感信息验收**使用隔离库、合成数据和模拟模型端点。新增含多处敏感值的中文文档，分别移动、修改、删除命中值，核对每个版本的类型和位置。在分块边界和摘要截断处放置测试值，检查 MCP 各读取路径、回执、错误和模型请求体，确认保留非敏感上下文且无原值或残片。覆盖草稿与已发布版并存、旧库补扫、规则升级、扫描失败、禁止外发和脱敏回写。未获授权时模型请求数必须为零。

| v1.3.0 | 目标命令 |
| --- | --- |
| `dk init`、`dk status`、`dk doctor` | 保持原命令，无需迁移 |
| `dk stats --usage`、`dk cache clear` | `dk report get --kind usage`、`dk cache clear` |
| `dk new TITLE`、`dk add FILE` | `dk create TITLE -s pay`、`dk create -s pay --file FILE` |
| `dk ls pay`、`dk show ID`、`dk edit ID` | `dk list -s pay`、`dk get ID`、`dk edit ID` |
| `dk search QUERY pay`、`dk context QUERY --space pay` | `dk search QUERY -s pay`、`dk context get QUERY -s pay` |
| `dk history ID`、`dk rollback ID OLD --revision REV` | `dk revision list ID`、`dk rollback ID OLD --if-revision REV` |
| `dk rm ID`、`dk ls --trash`、`dk rm ID --restore` | `dk archive ID`、`dk list --archived`、`dk unarchive ID` |
| 无永久删除命令 | `dk delete ID`，仅限已归档文档 |
| `dk space`、`dk space --archived` | `dk space list`、`dk space list --archived` |
| 无按名称搜索空间的命令 | `dk space search QUERY`，仅匹配空间名 |
| `dk space rm NAME`、`dk space restore NAME` | `dk space archive NAME`、`dk space unarchive NAME` |
| `dk import PATH --sync`、`dk sync pay` | `dk source create PATH -s pay`、`dk source sync -s pay` |
| `dk duplicates`、`dk ls --stale` | `dk issue list --kind duplicate`、`dk issue list --kind stale` |
| `dk review`、`dk review ID` | `dk review list`、`dk review get ID` |
| `dk index --rebuild`、`dk index --embed --failed` | `dk index rebuild -s pay`、`dk index retry -s pay` |
| `dk backup DIR`、`dk restore BACKUP DIR` | `dk backup create DIR`、`dk backup restore BACKUP DIR` |
| `dk mcp`、`dk mcp --space pay` | `dk mcp serve`、`dk mcp serve -s pay` |

升级时将旧回收站中的文档视为已归档，保留原 ID 和历史。旧命令 `dk rm ID` 只能提示改用归档命令，绝不能映射为永久删除。

**第一批**统一命名、范围、回执、帮助和风险提示。逐一核对命令示例、帮助、补全和 MCP 工具清单。旧命令及被移除的参数必须给出迁移提示，旧版限定空间的 MCP 启动命令不得降级成全局连接。将来源缺失接入有效性判断，先实现 `dk issue list` 和 `dk verify ID`。复测项目有数据、默认库为空时搜索与上下文的范围。对照测试有效、到期、源文件缺失和扫描失败，禁止把过滤后为空解释为库里没有知识。

**第二批**统一归档操作，补齐永久删除、版本差异和替代关系。验收以下情形。

- 使用相同的文档 ID 和空间名，分别测试 `dk archive ID` 和 `dk space archive ID` 及对应的取消归档操作。确认只变更指定目标，目标缺失或权限不足时均不写入。
- 在 pay 中放入包含 go 的文档，另建名称包含 go 的测试空间。`dk search "go" -s pay` 与 `dk search "go" --space pay` 只能返回 pay 内的文档。`dk space search "go"` 只返回名称匹配的可见空间。对比 `dk list -s pay` 和 `dk space list` 的结果类型。
- 验证空间选项缺值、误把空间名作为文档查询的额外位置参数时均报错。限定空间的 MCP 连接不得扩展到其他空间。
- 旧回收站内容可从归档列表找回。归档后常规 CLI 和 MCP 查询不返回正文，重建索引和取消空间归档也不会使其重新出现。
- 取消归档后保留原 ID、版本历史和审核状态，已撤销的外发权限不恢复。
- 删除正常文档、仅归档了所在空间的文档或确认期间已取消归档的文档均失败，不更改数据。取消确认或版本变化时也不执行删除。
- 人工确认删除已归档文档后，无法通过取消归档或版本回滚找回。清理中断可重试。MCP 不提供永久删除工具。

验证待审修订不覆盖旧版本。用同项目不同标题的「重试 3 次」和「重试 8 次」验证冲突提示，再用不同环境的两条规则验证不会误合并。

**第三批**完善迁移、批量整理、标签合并、使用反馈与 TUI。验证目标权限、引用、来源和审计记录。用只读、单空间、禁用空间管理和完整 Hub 检查每种工具可见性。

建议把改变默认读取范围、要求显式写入目标和变更机器输出等破坏性调整放入下一主版本。旧命令若移除，应返回明确的替代命令。不得将旧的删除、授权或全局参数静默解释为更宽权限的操作。
