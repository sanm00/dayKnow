# DayKnow 离线检索验收

Go 1.25.0 · macOS arm64 · 临时库 · [使用手册](../docs/benchmark.md) · [审核策略复验](review.md) · [1.5.0 项目与归属复验](ownership.md) · [TUI 复验](tui.md)

## 重构前后对照

先固定文档内容，对比重构前后的两个模式和三个题集。432 次查询的排名、章节命中、引用、上下文证据及误报逐项一致。312 道合成正例、24 道负例、120 道模拟路由题也一致。比较时排除耗时与内存分配，复核组的报告名称从 `accept` 改为 `verify`。更新文档后再跑一次，六组的首条命中率、Recall@10 和证据覆盖均保持不变。题目、标签和门槛未调整。

## 文档

[28 篇 Markdown](../scripts/benchmark/testdata/documents.txt) · [开发与验收题](../scripts/benchmark/testdata/documents.tsv) · [复核题](../scripts/benchmark/testdata/verification.tsv)

| 模式与题集 | 正例 / 负例 | Top1 | MRR@10 | Section@10 | 上下文有证据 | 搜索 / 上下文误报数 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Smart 开发 | 56 / 10 | 91.07% | 0.9524 | 94.64% | 89.29% | 1 / 1 |
| Smart 验收 | 80 / 20 | 98.75% | 0.9917 | 97.50% | 97.50% | 2 / 2 |
| Smart 复核 | 40 / 10 | 92.50% | 0.9625 | 100.00% | 92.50% | 1 / 1 |
| Guided 开发 | 56 / 10 | 89.29% | 0.9435 | 94.64% | 89.29% | 1 / 1 |
| Guided 验收 | 80 / 20 | 91.25% | 0.9542 | 97.50% | 97.50% | 3 / 3 |
| Guided 复核 | 40 / 10 | 90.00% | 0.9500 | 100.00% | 92.50% | 1 / 1 |

六组 Top3 和 Recall@10 均为 100%，无 HTTP 外发尝试。Smart 和 Guided 分别要求 Top1 ≥ 90%、85%，搜索和上下文的误报率分别不得超过 10%、15%。两者都要求 Top3 ≥ 80%、Recall@10 ≥ 95%、MRR@10 ≥ 0.75、Section@10 ≥ 90%、上下文有证据 ≥ 85%、外发尝试为零。误报率在部分题集已达上限。

## 合成与路由

| 笔记数与对比基线 | Guided Top1 | Recall@10 | MRR@10 | 负例误报 | 对比检查 |
| --- | ---: | ---: | ---: | ---: | --- |
| [100](synthetic-baseline.json) | 91.99% | 98.72% | 0.9471 | 3/24 | 通过 |
| [1,000](synthetic-1000.json) | 91.99% | 97.44% | 0.9432 | 3/24 | 通过 |
| [10,000](synthetic-10000.json) | 91.67% | 97.12% | 0.9400 | 3/24 | 通过 |

100 篇使用重构前的基线，另外两组沿用上轮同规模基线。`--check-regression` 检查 Recall、MRR、Top1 和误报率。100 篇、K=10 的 Guided 还要求 Recall ≥ 95%、MRR ≥ 0.90、Top1 ≥ 85%、误报率 ≤ 12.5%。12 道手册测试的前五名排名与重构前一致。

Smart 在 120 道合成题上 Recall@10 为 100%，向量请求 16 次、重排请求 9 次。与各 120 次的模拟基线相比，分别减少 86.67% 和 92.50%，高于 60% 和 70% 的门槛。合成召回率至少为 95%。模拟数据不能用于推算实际费用。

## Cobra 跨项目验收

使用 Cobra v1.10.2 的 [17 篇公开 Markdown](../scripts/benchmark/testdata/cobra-files.txt)，两组各 20 道正例、6 道负例。检索和上下文均无误报，无 HTTP 外发尝试。两组分别按上面的 Smart 门槛计分。优化前后文档和题目哈希一致，未改目标章节、评分器、K 值或上下文预算。

| Smart 题组 | Top1 | Top3 | Recall@10 | MRR@10 | Section@10 | 上下文有证据 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 原始题，优化前 | 95% | 95% | 100% | 0.9583 | 70% | 90% |
| [原始题，优化后](../scripts/benchmark/testdata/cobra-original.tsv) | 95% | 100% | 100% | 0.9667 | **90%** | 95% |
| [唯一章节题，优化后](../scripts/benchmark/testdata/cobra-unique.tsv) | 100% | 100% | 100% | 1.0000 | 100% | 100% |

两组各连续复测 3 次，结果一致。原题的章节命中由 14/20 提高到 18/20，恰好达到门槛。仅保留每篇文档的主摘录时命中 17/20。新增的三次主摘录命中分别涉及函数用途、整棵命令树的生成示例和私下报告漏洞的步骤。

第 12 题询问 Markdown 回调，首条结果仍给出定制说明。第 7 条结果补充了同一版本文档中 `GenMarkdownTree` 的调用示例，命中原题指定章节。这条示例使用前十条结果内的空位，文档排名、召回和引用各计一次。关闭补充示例复测，仅此题的章节得分变化。

第 14 题的 `GenYamlTreeCustom` 签名和第 18 题的披露流程均命中直接答案，但原标记 `GenYamlTree`、`maintainers` 在其他章节先出现。这两题仍按未命中章节计分。原始题已用于调试，不能单独代表未知项目的表现。

## 复现

在仓库根目录执行。报告目录和输出文件名应未被占用。先定位锁定的 Cobra 模块，避免环境变量为空时跳过跨项目检查。最后一条命令可单独复测两套 Cobra 题组。

```sh
export DAYKNOW_HOME="$(mktemp -d)"
go mod download github.com/spf13/cobra
export DK_COBRA_DOCS="$(go list -m -f '{{.Dir}}' github.com/spf13/cobra)"
test -d "$DK_COBRA_DOCS" || exit 1
DK_BENCHMARK_DIR="$PWD/.benchmark/check" make check build
go test -race ./...
./scripts/benchmark.sh --synthetic --compare reports/synthetic-baseline.json --check-regression
./scripts/benchmark.sh --synthetic --size 1000 --compare reports/synthetic-1000.json --check-regression
./scripts/benchmark.sh --synthetic --size 10000 --compare reports/synthetic-10000.json --check-regression
go test -count=1 -v ./scripts/benchmark -run '^TestCobraMarkdown$'
```

本轮与优化前逐题对比，DayKnow 六组共 432 次查询的目标排名、章节得分和上下文证据均一致。三档合成题的排名与优化前也完全一致。与仓库较早的万篇基线相比，Guided 第 109 题从第 1 位降到第 2 位，第 122、230 题分别从第 3 位升到第 2、1 位。这些差异在本次优化前已存在。

本地通过 `make check build`、`go test -race ./...`、CLI 和 MCP 冒烟、离线质量测试、升级与恢复检查。CLI 与测试生成的六组文档逐题结果一致。本轮多项检查并行运行，规模对比仅用于质量验收，未设置 P95 延迟门槛。

CI 配置为按平台保存 Artifact，仓库只维护基线与验收摘要。本地已验证 10 份离线 JSON 的生成，远端上传尚未演练。本次未执行源码检索、付费模型测试、打包或远端发布。
