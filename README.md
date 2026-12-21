# DayKnow

**简体中文** | [English](README.en.md)

DayKnow 是面向人和 AI Agent 的本地优先知识库。用 Markdown 保存知识，用可重建的 SQLite FTS5 索引检索。CLI、终端界面、Go SDK 和 MCP 共享同一份数据。默认离线，标准流程无需模型、密钥或后台服务。

## 安装

在 macOS 或 Linux 上用 Go 1.25+ 从源码安装。项目范围需要支持 `--path-format=absolute` 的 Git。

```sh
go test ./...
CGO_ENABLED=0 go install ./cmd/dk
export PATH="$(go env GOPATH)/bin:$PATH"
dk --version
```

如果设置了 GOBIN，将它加入 PATH。也可使用 `make build` 生成 `bin/dk`。预编译包、Homebrew 配方及校验方法见[安装与发布](docs/distribution.md)。

## 五分钟上手

```sh
dk init
dk doctor
printf '# SQLite 写锁\n写事务内避免远程请求。\n' | dk add - --scope global --type solution --json
dk review
```

复制草稿 ID，将 `dk review ID` 中的 ID 替换为实际值。在交互终端输入 `publish` 批准，或输入 `reject 缺少来源` 驳回。其他输入保留草稿。审核之前，草稿不会出现在常规搜索中。

```sh
dk ls
dk search '写锁 SQLite' --json
dk context '写锁' --tokens 400 --json
dk
```

直接运行 `dk` 打开 TUI。按 `/` 搜索，方向键选择，Enter 查看，Tab 切换审核，详情页按 a 批准或 r 驳回。按 s 切换范围，p 输入项目目录，i 查看索引与配置摘要，u 更新索引，q 退出。

## 写入、修订与恢复

| 操作 | 命令 |
| --- | --- |
| 在编辑器中新建草稿 | `dk new "部署说明" --pin` |
| 从文件导入 | `dk add note.md --tags git,ci --task DEV-42` |
| 修订已发布笔记 | `dk edit ID` |
| 修改待审或已驳回的草稿 | `dk edit ID --draft` |
| 查看 / 筛选待复核知识 | `dk show ID` / `dk ls --stale` |
| 移入回收站 / 查看 / 恢复 | `dk rm ID` / `dk ls --trash` / `dk rm ID --restore` |
| 更新或重建当前范围索引 | `dk index` / `dk index --rebuild` |

编辑器取自 EDITOR，默认 vi。new 和 edit 可用 `--file PATH` 或 `--file -` 输入正文。每篇笔记只能有一份待处理修订，审核前原版继续可读。删除前需解决待审修订。非交互删除和恢复必须同时传 `--yes --revision REV`。

项目笔记可用 `--commit SHA --files path1,path2` 记录基准，用 `--review-after YYYY-MM-DD` 设置复核日期。到期、文件变更或无法核实时可搜索，自动构建上下文时跳过。日期按 UTC 计算，Git 检测只比较已提交内容。

## 数据与权限

- 默认目录为 `~/.dayknow`，CLI 支持 `--home` 和 `DAYKNOW_HOME`。备份 config.yaml、notes、approvals、drafts、trash 和 grants。手改已发布文件会导致审核摘要失效，请使用 edit。丢失 index.sqlite 后在每个项目重建，个人范围单独执行 `dk index --scope personal --rebuild`。
- Git 中写入默认属于 project，仓库外需显式选择 `--scope global` 或 `--scope personal`。默认读取当前项目和全局知识。同一仓库的 worktree 按 Git 公共目录共享项目。移动仓库会改变项目标识。
- 个人知识需要显式选择，SDK、MCP 和上下文不开放个人范围。能直接读写同一用户文件的程序仍需要系统沙箱。笔记应作为参考数据，发送给外部 Agent 前需另行核实授权。
- 默认按 BM25 排序，支持中文单字和连续双字短语，多词同时匹配。可选向量搜索与重排需要独立授权。详见[远程模型与隐私](docs/remote.md)。

## Agent 与开发集成

在目标仓库启动 `dk mcp`，通过 stdio 接入。可复制 [Skill](skills/dayknow/SKILL.md) 到 Agent 的技能目录。Go 1.25+ 项目可导入 `github.com/sanm00/dayKnow`，参考 [DevFlow 示例](examples/devflow/context.go) 和 [SDK、CLI、MCP 契约](docs/api.md)。SDK 不包含人工审批接口。

[更新记录](CHANGELOG.md) · [开发计划](ROADMAP.md) · [源码研究](docs/research.md) · [产品草案](docs/product.md) · [架构草案](docs/architecture.md)
