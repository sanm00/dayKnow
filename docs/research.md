# 源码研究与复用决策

**简体中文** | [English](research.en.md)

以下是指定提交的静态阅读结果。链接固定到实际检查的版本。未运行上游模型、服务或性能测试。

## QMD-Go 的检索路径

| 位置 | 源码行为 | 对 DayKnow 的影响 |
| --- | --- | --- |
| [query.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/cmd/qmd/query.go#L26-L128) | 每路取 max(4×limit,20)，关键词先行。存在向量表时尝试生成查询向量，失败仍可返回关键词。两路按虚拟路径累加 1/(60+名次)，没有重排 | 采用候选扩展和 RRF，显式报告降级原因。一个文档的多个向量块会重复贡献分数，需在各路先去重 |
| [search.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/internal/store/search.go#L21-L66) 与 [store.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/internal/store/store.go#L148-L164) | 仅保留 ASCII 字母、数字和单引号，各词前缀用 AND 连接。FTS 列顺序是 filepath、title、body，BM25 的 10 倍权重实际给了路径 | 纯中文查询变空，混合查询可能退化成只搜英文。独立实现查询构造，给标题、标签和正文明确指定权重 |
| [chunk.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/internal/store/chunk.go#L3-L63) | 默认 3200 长度、480 重叠，末段找断点。Go 字符串按字节切片 | 长中文无断点时可能切断 UTF-8。按 Markdown 结构分块，记录原文行号 |
| [embedding.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/internal/store/embedding.go#L132-L205) | 加载所有活跃块及全文，逐行余弦比较、双循环排序。未限制集合和模型。向量元数据主键只有 hash、seq | 即使 FTS 限定集合，向量仍可能引入其他集合。两路必须先过滤，空间键包含模型版本，扫描阶段不加载全文 |

[go.mod](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/go.mod) 使用 Go 1.25、go-sqlite3、Cobra、MCP Go SDK 和本地替换的 llama.cpp 绑定。核心检索位于 internal，融合又耦合在命令层。建议独立选用 Cobra 和官方 MCP Go SDK，独立实现检索，不引入 QMD-Go 模块或其本地模型构建流程。[README](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/README.md#L449) 声明 MIT，未找到单独的 LICENSE 文件。如需复制代码，应先核实完整授权和版权声明。

## QMD 原版提供的对照

[分块](https://github.com/tobi/qmd/blob/efce8a2f0e4a4e0a7de00757e1dd4c786691d779/src/store.ts#L279-L488)识别代码围栏和候选断点。[混合查询](https://github.com/tobi/qmd/blob/efce8a2f0e4a4e0a7de00757e1dd4c786691d779/src/store.ts#L6957-L7238)先用带过滤条件的 BM25 探测强命中，再按需扩展查询、批量嵌入、融合并重排。[融合函数](https://github.com/tobi/qmd/blob/efce8a2f0e4a4e0a7de00757e1dd4c786691d779/src/store.ts#L6063-L6105)给头部结果额外奖励，后续按名次调整重排权重。值得借鉴的是保留每步排名和命中出处。DayKnow 初版不做生成式查询扩展，先建立可解释的等权基线，再用本地评测决定是否引入奖励。[MIT 许可](https://github.com/tobi/qmd/blob/efce8a2f0e4a4e0a7de00757e1dd4c786691d779/LICENSE)下也无需引入 TypeScript 运行时。

## Basic Memory 的知识组织

- [解析器](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/markdown/entity_parser.py#L178-L232)从 Markdown token 提取观察项和关系，普通链接保留作者写的路径，稍后解析目标。DayKnow 以一篇笔记为审核单位，保留原文和显式引用，暂不为每条观察项建立独立生命周期。
- [写入准备](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/services/entity_service.py#L306-L346)集中处理 permalink 和冲突。[移动识别](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/index/local_moves.py#L272-L310)通过校验和匹配删除与创建事件。DayKnow 在受管 Markdown 中生成稳定 ID，允许改名和改内容同时发生，避免把两份相同正文误合并。
- [上下文工具](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/mcp/tools/context.py#L217-L258)按标识符和深度读取关系邻域。DayKnow 初期只在详情中展示一跳关联和反向引用，逐条重新检查可见性，避免大范围读取个人知识。
- [多文字索引](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/repository/script_ngrams.py#L168-L187)把单字和连续双字变成可移植的索引文本。下方实验验证其中的双字思路。
- [项目声明](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/pyproject.toml)为 AGPL-3.0-or-later。只借鉴设计，独立编写 Go 逻辑与测试，不移植其源码或引入 Python 服务。

## 可复现的中文 FTS5 实验

在 Python 自带的 SQLite 3.53.1 上运行下列小样本。仅对比连续子串召回，不代表中文语义检索质量或未来 Go 驱动的性能。

```python
import sqlite3
db = sqlite3.connect(":memory:")
db.execute("CREATE VIRTUAL TABLE f USING fts5(raw, grams)")
for t in ["跨会话长期记忆共享", "长期任务与短期记忆", "长期记忆", "记忆长期"]:
    db.execute("INSERT INTO f VALUES (?,?)",
               (t, " ".join(t[i:i+2] for i in range(len(t)-1))))
def hits(expr):
    return {r[0] for r in db.execute("SELECT raw FROM f WHERE f MATCH ?", (expr,))}
assert hits("raw:长期记忆") == {"长期记忆"}
assert hits('grams:"长期 期记 记忆"') == {"长期记忆", "跨会话长期记忆共享"}
```

默认分词只命中独立短句。双字短语额外命中长句，同时排除了词序颠倒和中间插入其他内容的文本。下一步需单独测单字、中文标点、英文标识符、跨块短语和索引体积。
