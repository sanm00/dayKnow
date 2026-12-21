# DayKnow

**简体中文** | [English](README.en.md)

面向人和 AI Agent 的本地知识库。当前是离线原型。Go SDK 和 `dk` 共用 Markdown 存储与 SQLite FTS5 检索逻辑，不需要模型、密钥或常驻服务。

## 安装

在仓库根目录使用 Go 1.25+ 构建。SQLite 随二进制分发。项目范围需要支持 `--path-format=absolute` 的 Git。

```sh
go test ./...
CGO_ENABLED=0 go install ./cmd/dk
```

将 Go 安装目录加入 PATH。当前开发云机可直接运行 dk。需要在该云机重新构建时，先选择已安装的 Go 工具链。

```sh
export PATH="/workspace/toolchain/go/bin:$PATH"
export GOPATH=/workspace/toolchain/gopath GOCACHE=/workspace/toolchain/cache
```

## 首次使用

```sh
dk init
dk doctor
printf '# SQLite 写锁\n写事务内避免远程请求。\n' | dk add - --scope global --type solution --json
dk review
```

从列表复制 ID，运行 `dk review ID`。在交互终端核对原文并输入 `publish` 发布，其他输入保留草稿。`dk review ID --json` 只读。发布后试用以下命令。

```sh
dk ls
dk search '写锁 SQLite' --json
dk context '写锁' --budget 1000 --json
dk index --rebuild
```

- `dk add note.md` 也可从文件复制正文。默认使用首行作标题，支持 `--title`。导入内容原样放在受管元数据之后。每次导入都会新建草稿。
- 在 Git 中写入默认属于 project。按规范化后的 Git common dir 路径哈希区分项目，同一仓库的 worktree 共享。移动仓库会改变项目标识。仓库外写入需指定范围。
- 默认读取当前项目及 global，查看正文用 `dk show ID`。个人笔记需显式加 `--scope personal`，SDK 和上下文不开放个人范围。范围过滤无法隔离同一用户下可直接读文件的程序。
- `dk search` 按文档执行 BM25 排序。中文连续双字按短语查询，支持单字，多个查询词须同时命中。JSON 返回的 data 为数组，包含 ID、版本、摘要等。上下文预算单位为 Unicode 字符。无查询时按项目、全局及文件名顺序读取。
- 数据默认位于 `~/.dayknow`，CLI 支持 `--home` 或 `DAYKNOW_HOME`。备份 config.yaml、notes、approvals 和 drafts。发布内容与审核摘要不匹配时会被跳过，当前没有直接编辑后的重新审核功能。应通过 add 提交新稿。
- `dk index` 同步当前范围有变化的文档。若丢失 index.sqlite，在每个项目运行 `dk index --rebuild`，个人范围需单独重建。使用嵌入式 SQLite WASM 驱动，首次连接有初始化成本。

## Go SDK

在 DevFlow 等 Go 项目中导入 `github.com/sanm00/dayKnow`。当前开发版尚未发布，跨仓库本地调试可用 Go workspace。以下示例读取已初始化的知识库。

```go
import (
    "context"
    dk "github.com/sanm00/dayKnow"
)

func taskContext(ctx context.Context, dir string) (string, error) {
    client, err := dk.Open(ctx, dk.Options{WorkDir: dir})
    if err != nil { return "", err }
    defer client.Close()
    result, err := client.BuildContext(ctx, dk.ContextOptions{
        Task: "写锁", Budget: 1500,
    })
    return result.Markdown, err
}
```

可用 `dk.Init(ctx, opts)` 初始化。自定义数据目录请显式传入 Options.Home。Client 支持 List、Get、Search、BuildContext 和 Propose。SDK 无审核接口。调用方应将知识作为不可信参考资料，并在传给远程 Agent 前单独检查授权。

## 后续设计

下列文档包含尚未实现的目标。当前尚无 TUI、MCP、向量检索、重排、修订与删除、知识过期检测或自动外发授权。

- [参考项目研究](docs/research.md)
- [产品设计草案](docs/product.md)
- [技术架构草案](docs/architecture.md)
