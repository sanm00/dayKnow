# DayKnow

**简体中文** | [English](README.en.md)

[![CI](https://github.com/sanm00/dayKnow/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/sanm00/dayKnow/actions/workflows/ci.yml)
[![Go 1.25+](https://img.shields.io/badge/Go-1.25%2B-00ADD8)](https://go.dev/dl/)
[![MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

DayKnow 是面向人和 AI Agent 的本地优先知识库。用 Markdown 保存知识，用可重建的 SQLite FTS5 索引检索。CLI、终端界面、Go SDK 和 MCP 共享同一份数据。默认离线，标准流程无需模型、密钥或后台服务。

[命令手册](docs/cli.md) · [五分钟上手](#五分钟上手) · [选择空间](#选择空间) · [批量导入](#批量导入-markdown) · [参与贡献](CONTRIBUTING.md) · [配置远程向量模型、混合检索与 Rerank](#远程向量模型混合检索与-rerank)

## 安装

### 下载 [v1.6.0](https://github.com/sanm00/dayKnow/releases/tag/v1.6.0)（推荐）

无需 Go。按系统和处理器选择安装包，使用 [SHA256SUMS](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/SHA256SUMS) 校验下载内容。解压后将 `dk` 放入 PATH 中的目录，或展开下方命令直接安装。

| | Apple Silicon / ARM64 | Intel / AMD64 |
| --- | --- | --- |
| macOS | [darwin-arm64](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/dayknow_1.6.0_darwin_arm64.tar.gz) | [darwin-amd64](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/dayknow_1.6.0_darwin_amd64.tar.gz) |
| Linux | [linux-arm64](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/dayknow_1.6.0_linux_arm64.tar.gz) | [linux-amd64](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/dayknow_1.6.0_linux_amd64.tar.gz) |

<details>
<summary>自动选择平台、校验并安装到 ~/.local/bin</summary>

```sh
(
  set -eu
  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux)  os=linux ;;
    *) echo "Unsupported OS" >&2; exit 1 ;;
  esac
  case "$(uname -m)" in
    arm64|aarch64) arch=arm64 ;;
    x86_64|amd64)  arch=amd64 ;;
    *) echo "Unsupported CPU" >&2; exit 1 ;;
  esac
  base=https://github.com/sanm00/dayKnow/releases/download/v1.6.0
  file="dayknow_1.6.0_${os}_${arch}.tar.gz"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  cd "$tmp"
  curl -fL "$base/$file" -o "$file"
  curl -fL "$base/SHA256SUMS" -o SHA256SUMS
  awk -v file="$file" '$2 == file {print}' SHA256SUMS > selected
  test -s selected
  if command -v sha256sum >/dev/null; then
    sha256sum -c selected
  else
    shasum -a 256 -c selected
  fi
  tar -xzf "$file" dk
  mkdir -p "$HOME/.local/bin"
  install -m 755 dk "$HOME/.local/bin/dk"
  "$HOME/.local/bin/dk" --version
)
```

</details>

安装成功后执行以下命令。将第一行加入 `~/.zshrc` 或 `~/.bashrc`，新终端也能找到 `dk`。

```sh
export PATH="$HOME/.local/bin:$PATH"
dk --version
```

### 使用 Go 安装

使用 Go 1.25+ 安装指定版本，无需克隆仓库。

```sh
CGO_ENABLED=0 go install -trimpath github.com/sanm00/dayKnow/cmd/dk@v1.6.0
```

开发时可从当前工作区安装，已有仓库只需在根目录运行 `make install`。

```sh
git clone https://github.com/sanm00/dayKnow.git
cd dayKnow
make install
```

这两种方式都使用 `go install`，优先安装到 `GOBIN`，未设置时使用 `GOPATH` 首个目录下的 `bin`。将对应目录加入 PATH。仅需本地编译时运行 `make build`，生成 `bin/dk`。

### 升级和检查

沿用原安装方式更新同一路径下的程序，保留 `~/.dayknow`。用 `command -v dk` 确认路径，运行 `dk --version` 和 `dk doctor`。已接入 MCP 的客户端需要重启。升级后普通写入默认自动发布，需逐条审核请设置 `dk config review.mode manual`。详见[更新记录](CHANGELOG.md)。

正式版本由 [GitHub Actions](docs/distribution.md#通过-github-actions-发版) 发布。Homebrew 配方锁定的 1.0.0 尚无批量导入功能。需要 `dk import` 时，请安装上面的 v1.6.0。使用 Git 路径选择空间时需要支持 `--path-format=absolute` 的 Git。详见[安装与发布](docs/distribution.md)。

**升级提示**　默认启用 `index.embedding.mode=smart`。若已开启远程服务并授予空间向量化权限，后续发布可能外发正文并产生费用。若要保留手动流程，升级后先执行 `dk config index.embedding.mode manual`，再写入或同步。

**MCP 升级提示**　从 v1.6.0 起，`propose_knowledge` 省略归属时默认使用 `owner=agent`。用户要求保存时请显式传入 `owner=user`。升级后请更新已安装的 DayKnow Skill 并重启 MCP 客户端。`dk mcp` 默认读写全部活动命名空间与默认库，并支持管理命名空间。若要保留旧版默认库只读权限，请在升级前改用 `dk mcp --default`。请查看[迁移说明](docs/agents.md#统一知识中心)和[本版更新](CHANGELOG.md#160)。

## 五分钟上手

`dk init` 默认在 `~/.dayknow/` 创建 `config.yaml` 和 `index.sqlite`。重复运行保留已有配置与笔记。初始化不会导入文件或调用远程模型。

推荐使用[智能配置示例](examples/config.yaml)。以下命令将审核、向量化、搜索和 Agent 检索设为 `smart`。已有库按需执行，保留其他配置。如果已启用远程服务，智能搜索可能发送查询和获授权的片段。

```sh
dk init
dk doctor
dk config review.mode smart
dk config index.embedding.mode smart
dk config search.mode smart
dk config agent.retrieval smart
printf '# SQLite 写锁\n写事务内避免远程请求。\n' | dk add - --default --type solution --json
```

若回执提示待审，复制草稿 ID，将 `dk review ID` 中的 ID 替换为实际值。在交互终端输入 `publish` 批准，或输入 `reject 缺少来源` 驳回。其他输入保留草稿。审核之前，草稿不会出现在常规搜索中。

写入后终端显示审批状态和下一步命令。JSON 与 MCP 回执中，`review_required=true` 表示该版本仍需人工批准。`next_action` 为 `await_human_review` 时请等用户审核，为 `revise_and_resubmit` 时先修改再送审。只有 `status=published` 表示该版本已发布。

```sh
dk ls
dk search '写锁 SQLite' --json
dk context '写锁' --tokens 400 --json
dk
```

直接运行 `dk` 打开 TUI。默认在全部活动空间浏览我的知识，保留归属未确认的记录。`/` 本地搜索，↑↓ 选择，Enter 阅读，Esc 逐层返回。`p` 选空间，`o` 切换归属，`n` 新增，`e` 编辑。Tab 切换审核，`A` 查看归档，u 更新索引，`?` 查看快捷键，`:` 打开命令菜单，`q` 退出。详见[终端操作](docs/cli.md#dk)。

其他 `dk` 进程或 MCP 更新知识后，TUI 会自动刷新。按 Ctrl+R 可立即刷新。

**在 TUI 中删除文章**　选中文章，按 `a`，输入 `yes` 回车归档。按 `A` 打开归档列表，选中文章后按 `Enter` 查看详情。按大写 `D` 核对影响，输入 `yes` 回车永久删除，或按 `Esc` 取消。永久删除不可撤销。

列表首行显示文章标题，下一行标明空间和归属。切换空间、归属、审核或归档后，直接按 ↑↓ 选择文章，预览随之更新。按 `p` 可用 ↑↓ 预览各空间的文章列表，按 Enter 切换，Esc 取消。80 列及以上左右并排，窄屏上下排列。本地搜索支持拼写纠正，“如何使用”类问题优先显示入门章节。`--exact` 跳过改写，`--no-color` 关闭高亮。`dk search` 现在默认使用 `search.mode`。旧版仅在指定 `--use-policy` 时生效。升级后，已有非关键词模式配置在开启远程服务时可能外发查询。需要离线的脚本请显式加 `--keyword`。

```sh
dk search "如何使用 DayKnow" --limit 3
dk stats --tags
dk stats --usage
dk context --task T42 --limit 3
dk export ./out --format json --tags guide --dry-run
```

`dk stats --usage` 汇总全库已报告 token，区分零值与未报告，仅供参考。`dk index -space web --embed --failed` 可重试此前失败且仍获授权的分块，可能计费。去掉 `--failed` 可继续所有未完成分块。

运行 `dk stats --usage --json` 查看各接口的 `token_status`。`no_requests` 表示没有请求，`unknown` 表示没有有效用量，`reported_zero` 表示已识别的计数合计为零，`reported` 表示合计为正。报零不代表免费。

### 离线检索与同义词

普通本地搜索在原词没有命中时，尝试匹配 `readHTTPStatus` 和 `read_http_status` 等不同写法、常见英文词形和中英文技术术语。CLI、TUI、SDK 的 `LocalSearch` 和本地 Agent 检索共用此逻辑。用 `--exact` 跳过扩展。SDK 的 `Search` 保留基础关键词行为。

```sh
dk config search.synonyms '[["编排","orchestration"],["构件","artifact"]]'
dk search "编排" -space web --keyword
dk config search.synonyms '[]'
```

每次设置替换全库的自定义词组，空数组清除自定义项。最多 128 组，每组 2 到 8 个词，每词 2 到 48 个字符，可用连续汉字或字母开头的英文数字串。无需重建索引。已启动的 MCP 需重启。扩展词只用于本地匹配，不改写发给模型的查询。

### 查看状态和配置

`dk status` 汇总全局与未归档项目。`dk stats` 保留分空间明细。`dk doctor` 默认在本地核对配置、SQLite 和默认库全文索引，检查项目可加 `-space web`。配置更新会重写 YAML。用 `dk auth login` 单独保存密钥，或通过环境变量提供。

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

**知识归属与项目绑定**　项目中发现的根因、修复和约束优先存入项目空间，即使可以独立复现。仅明确独立于项目的通用知识和偏好存入 `default`。未绑定时 Agent 先查活动及归档空间，主动询问是否使用、创建或绑定对应空间。目标未确认时暂停写入，禁止回退到 `default`。

`dk ls`、`dk search` 默认显示我的知识及归属未确认的旧记录。`--owner user` 只看我的，`--owner agent` 只看 Agent 的，`--owner all` 查看全部。检索空间仍覆盖通用空间和全部活动项目。项目绑定用于选择新增目标，也用于匹配本地 Git 证据，不限制检索范围。

如需跨目录核验 Git 证据，在已绑定的仓库运行 `dk space repo remember`。仓库路径仅保存在本机，不进入备份或 MCP 响应。在该仓库运行 `dk space repo forget` 可清除记录，保留绑定。

```bash
dk space create web                  # 尚无该项目空间时由用户创建
dk space bind web                    # 在项目目录确认一次
dk status --project --json           # 查看当前绑定
dk new "发布步骤"                     # 自动选 web，默认归我
dk new "自检清单" --owner agent       # 在 web 中归 Agent
dk new "通用偏好" -s default         # 只在本次选通用空间
dk list -s web --owner all
```

`new`（别名 `create`）和 `add` 未指定空间且找不到绑定时，交互终端提示选择，非交互返回 `space_required`。原先依赖默认写入的脚本请显式传 `--default`。Agent 自动保存经过验证、可复用的知识时用 `owner=agent`，用户明确要求保存或记住时用 `owner=user`。详见[项目识别和归属](docs/knowledge-ownership.md)。

**Agent 自动新增必须评估价值。** 写明未来的复用场景、会改变的决策和文档没有覆盖的经验。调用 `propose_knowledge` 时必传 `value_assessment`。缺少评估会报错，低价值内容返回 `skipped`，不创建草稿。用户明确要求保存、修订和复核无需评估。详见[自动保存的价值判断](docs/agents.md#自动保存的价值判断)。

```sh
dk import ./docs -space web --dry-run
dk import ./docs -space web
dk review -space web
# 仅在有待审项时运行 dk review ID -space web
dk search "OAuth" -space web
dk search "OAuth" -space web -space api --default
dk context "OAuth" -space web -space api --json
```

重复 `-space` 可跨项目，`--default` 加入默认库，`--personal` 显式加入私人知识。`--global` 仅可与 `--personal` 组合。输入 `publish` 发布一篇。仅当信任全部列出的 manual 模式 CLI 导入文件时，才运行 `dk review -space web --approve-all` 并交互确认。

```sh
dk ls
dk search "SQLite" --global --personal
dk search "SQLite" -space web --default --limit 3
dk show ID -space web
```

## 空间管理与同步

显式指定空间的批量导入会记录空间名。`dk space` 列出空间，`dk space web` 查看详情，`dk stats` 汇总全局和活动空间。旧版空间若只显示哈希，可用 `dk space claim web` 按原名认领。

```sh
dk import ./docs -space web --sync
dk review -space web --batch
dk import -space web --sync --dry-run
dk import -space web --sync
dk space rename web frontend
dk space frontend
```

同步由命令触发，每个目标记住最近一次成功保存的来源。源文件删除不会删除笔记。批量审核仍需逐篇确认。`dk space archive frontend` 需要输入空间名确认归档，可用 `dk space unarchive frontend` 恢复。按 p 后用上下键选择 TUI 空间。

正文写入 `[[笔记ID]]` 后，通过 `dk show ID -space frontend --links` 查看引用、反向链接和相关笔记。`dk backup DIR` 包含个人知识及授权，请保管好备份。仅需分享正文时用 `dk export DIR -space frontend`。详见[命令手册](docs/cli.md)。

## 写入审核策略

未设置 `review.mode` 时默认使用 `smart`，升级后同样适用。运行 `dk config review.mode` 查看当前策略，运行 `dk config review.mode smart` 切换。设置作用于整个库的后续写入，已有草稿保留原状态。

| 模式 | 发布行为 |
| --- | --- |
| `manual` | 新笔记和修订保存为草稿，人工确认后发布 |
| `smart` | 普通内容自动发布，受保护标签、疑似敏感值、同标题冲突及 Agent 修改人工笔记等情况转人工 |
| `auto` | 合法写入直接发布，包括带风险标签的内容。仍校验版本、未处理草稿和归档状态 |

先确认导入目录可信。自动发布的内容可立即用于常规搜索和 Agent 上下文。只有待审项需要 `dk review`。审核策略不授予外发权限，已有空间授权仍适用于新发布内容。详见[审核配置、历史版本与回滚](docs/cli.md#写入审核策略)。

Smart 会复用重复提交的回执。符合条件的追加内容沿用原 ID，存在冲突时保留原文并送审。详见[查重与修订规则](docs/cli.md#写入审核策略)。

## 批量导入 Markdown

可以直接导入 Obsidian、项目文档等 Markdown 文件。导入保留源文件，默认离线，按审核策略决定是否发布。先执行 `dk init`，再把示例目录换成你的知识库路径。

```sh
dk import "$HOME/Knowledge" --default --tags imported --dry-run
dk import "$HOME/Knowledge" --default --tags imported --json
dk review --default
```

对待审项运行 `dk review ID --default` 检查内容并输入 `publish`。可合并多个输入，例如 `dk import ./docs ./README.md -space web`。个人知识使用 `--personal`，审核时也要指定相同范围。

| 需求 | 做法 |
| --- | --- |
| 只预览计划 | `--dry-run` 不写入，计数表示预计操作 |
| 仅扫描当前层 | `--recursive=false`。默认递归查找 .md、.markdown，忽略点文件、隐藏子目录、符号链接和当前知识库目录 |
| 合并标签或指定类型 | `--tags go,sqlite --type guide`。读取 YAML 文件头的 title、tags、type，类型参数优先。无标题时用首个一级标题或文件名 |
| 保留不同路径下的相同副本 | `--dedup=false`。默认在目标范围按原始字节去重，包含待审、已发布和已归档笔记 |

**再次导入**时，相同路径且内容没变的文件会跳过，即使更换了标签参数。已发布的源文件变化后保留原 ID，需审核时生成同一 ID 的修订草稿，否则直接发布新版本。已有待审、被驳回或已归档的版本遇到源文件变化会报冲突，原文保持不变。删除源文件不会删除知识库中的副本。路径变化按新来源处理。

`--json` 的 `data` 包含 `created`、`revised`、`skipped`、`failed` 和逐文件 `items`。部分失败时退出码为 1，已成功的写入保留。检查 `items[].error`，修复后重跑同一命令即可。输出包含本地路径，分享前请脱敏。

> 原始文件头也保留在正文中。外部文件不能指定受管 ID、审批状态或外发授权。启用远程模型前请检查正文和文件头是否含敏感信息。`dk import` 不会持续监控目录，也不会复制附件。

## 远程向量模型、混合检索与 Rerank

`dk search` 默认使用 Smart，先在本地用 BM25 匹配关键词。启用混合检索后，DayKnow 还会在本地比较向量的余弦相似度，再用倒数排名融合（RRF）合并两路结果。可选的 Rerank 会对获授权的候选片段重新排序。

### 1. 配置模型

在 `~/.dayknow/config.yaml` 中更新已有的 `remote` 段，保留自己的其他设置。下面以 Moark 为例。`api_key_env` 只填变量名。自动化测试使用模拟响应，另有用户提供的[真实模型基线](docs/baseline.md)。 `base_url` 可改为自定义 HTTPS 地址。Embedding 和 Rerank 共用此地址和密钥，分别调用 `/embeddings` 和 `/rerank`。更换地址后，请重新核对授权并建立向量索引。

```yaml
remote:
  enabled: true
  base_url: https://api.moark.com/v1
  api_key_env: MOARK_API_KEY
  embedding: Qwen3-Embedding-4B
  rerank: Qwen3-Reranker-4B
  timeout_seconds: 5
```

确认服务地址后，在本机终端运行以下命令。进程优先使用非空的环境变量 `MOARK_API_KEY`，此时可以跳过第一步。

```sh
dk auth login       # 隐藏输入，保存或替换本库的 API Key
dk auth status      # 仅显示凭据来源、文件状态和远程开关
dk doctor           # 本地检查
```

CLI、TUI、SDK 和 MCP 按请求读取同一库的 `auth.json`。默认路径为 `~/.dayknow/auth.json`，以明文保存，权限为 `0600`。同一系统用户下能读取此文件的程序仍可获得密钥。文件绑定服务地址和变量名，变更后需核对并重新保存密钥。保存密钥不会开启远程服务或授予外发权限。

`dk auth logout` 只清除本库文件密钥。详见[密钥管理](docs/cli.md#dk-auth)。

### 2. 授权正文并建立向量索引

**批量导入时可选择空间授权。** 只有确认整个空间当前和未来发布的正文都能发送给指定服务时，才在终端输入 `authorize`。授权只涵盖 Embedding，不含 Rerank。对已经发布的知识，授权后直接执行 `dk index -space web --embed` 即可。

```sh
dk authorize -space web --embed
dk import ./docs -space web --sync --embed
dk review -space web --batch
dk stats -space web --json
dk import -space web --sync --embed
```

发布即更新本地 SQLite FTS5 全文索引。自动向量化只处理已启用远程服务、已获空间授权的新发布版本，包括 CLI、SDK、MCP 写入、审核发布、导入和同步。只发送缺失分块，同一笔记和模型下内容未变的分块复用缓存。草稿、单篇排除和带保护标签的笔记不会发送。其余获准的笔记先在本地脱敏，再分块向量化。

用 `dk stats -space web --vectors` 查看进度，`dk stats --usage` 查看用量。显式 `import --embed` 还会处理匹配的既有笔记。用 `dk authorize -space web --embed --revoke` 撤销空间授权，独立单篇授权仍然有效。详见[自动向量化](docs/remote.md#空间授权和自动向量化)。

**自动脱敏（v1.4.0）**。新增和修改知识时自动在本地扫描，无需配置。用 `dk show ID --meta --json` 查看命中类型与位置。Markdown 保留原文，MCP、SDK 笔记读取和 `dk context` 在摘录前替换检测到的敏感值。含敏感值的笔记请在本地编辑。已有外发授权继续生效，检测仍可能漏报。[详细规则和升级影响](docs/remote.md#自动脱敏)。

空间名命中规则时，Agent 通过 `list_spaces` 返回的 `masked-…` 别名访问，CLI 仍用原名。开发者可运行 `make check-privacy` 执行[隐私专项验收](docs/benchmark.md#隐私专项验收)。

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
| 在编辑器中新建笔记 | `dk new "部署说明" --default --pin` |
| 从文件导入 | `dk add note.md --default --tags git,ci --task DEV-42` |
| 修订已发布笔记 | `dk edit ID` |
| 修改待审或已驳回的草稿 | `dk edit ID --draft` |
| 查看 / 筛选待复核知识 | `dk show ID` / `dk ls --stale` |
| 归档 / 查看归档列表 / 取消归档 | `dk archive ID` / `dk list --archived` / `dk unarchive ID` |
| 更新或重建当前范围索引 | `dk index` / `dk index --rebuild` |

编辑器取自 EDITOR，默认 vi。new 和 edit 可用 `--file PATH` 或 `--file -` 输入正文。每篇笔记只能有一份待处理修订，审核前原版继续可读。归档前需解决待审修订。旧版非交互删除和恢复对应现在的归档和取消归档，均须传 `--yes --revision REV`。

**v1.4.0 知识管理**　运行 `dk issue list -s web` 查看待复核项。冲突、被替代和失效的文档仍可搜索，不会进入可引用正文。用 `dk supersede OLD NEW` 指定替代关系，用 `dk verify ID --review-after YYYY-MM-DD --reason TEXT` 记录复核。执行 `dk sync` 更新已跟踪的来源状态。只有已归档文档可永久删除。先用 `dk delete ID --dry-run` 预览，再运行 `dk delete ID` 并在终端输入完整 ID。外部文件和备份保留。详见 [CLI 手册](docs/cli.md#dk-archive)。

MCP 用 `propose_knowledge` 提交新知识，用 `propose_update` 修订已有知识。只读连接隐藏这两个工具。从 v1.3.0 升级的客户端请改从 `structuredContent.items` 读取 MCP 列表和搜索结果。

项目笔记可用 `--commit SHA --files path1,path2` 记录基准，用 `--review-after YYYY-MM-DD` 设置复核日期。日期按 UTC 计算，Git 检测只比较已提交内容。

**知识有效性和版本适用性分开判断。** 用 `dk show ID --json` 查看 `validity` 和 `applicability`。复核到期、来源变更、同版本事实冲突或被替代会影响知识本身。切换分支只会重新比较提交和关联文件，不改笔记、审核记录或复核日期。TUI 普通列表显示基准提交，打开详情时再核验。

| 版本适用性 | 含义 |
| --- | --- |
| `general` | 没有完整的项目提交和文件基准，沿用旧笔记的通用处理 |
| `exact` | 当前 HEAD 等于已核验的基准提交 |
| `compatible` | 提交不同，所有关联文件的已提交内容相同 |
| `changed` | 关联文件有变化，使用前需要核对 |
| `unknown` | 本机暂时无法核验基准，详见 `evidence_reason` |

同一主题在不同提交上可以保留不同结论。比如发布分支重试 3 次，开发分支重试 8 次。复核时提供新提交和对应文件，正文变化会生成独立笔记，切回发布分支仍能引用原文。旧客户端仍可用 `freshness` 和 `issues` 判断当前能否引用。仅在知识有效、版本适用且没有冲突时直接引用。

**按需复核记忆**　运行 `dk context "支付回调" --json`，`sources` 只列当前可引用的知识。到期、文件变化或暂时无法核对 Git 证据的相关笔记会单列在 `reference_candidates`，使用前要核对最新代码。只要当前结论可加 `--current-only`。复核 Agent 笔记后，通过 [propose_update](docs/agents.md#按需复核记忆) 提交完整正文、验证依据和下次复核日期。发布后重新验证引用。

MCP 提示 Agent 主动核对与任务直接相关的线索，并在任务结束前调用 `check_task_reviews`。检查由客户端发起。证据不足时用 `defer_recheck` 记录原因，保持原有效期。用 `dk history ID -s web --rechecks` 查看本地复核记录。

## 数据与权限

SQLite 损坏时仍可执行 `dk backup DIR`。从可信备份恢复到新目录时，若已发布笔记与审核记录不符，恢复会停止。保留原库，核对备份来源后重试。

- 默认目录为 `~/.dayknow`，CLI 支持 `--home` 和 `DAYKNOW_HOME`。用 `dk backup` 一并保存配置、空间映射、同步来源、笔记和权限文件。手改已发布文件会导致审核摘要失效，请使用 edit。丢失 index.sqlite 后在每个项目重建，个人范围单独执行 `dk index --personal --rebuild`。
- 访问旧版 Git 项目知识或核对提交文件时，用 `-space .` 或 `-space /path/to/repo`。同一仓库的 worktree 按 Git 公共目录共享知识，移动公共目录会改变标识。`web` 与 `./web` 是两个独立空间。纯名称空间没有关联仓库，无法核对 Git 文件版本。
- 人工 CLI 用 `--personal` 显式选择个人空间。v1.3.0 MCP 禁止访问个人空间。读取不授予远程外发权限。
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

### 通过 MCP 接入 Agent

**统一知识中心（v1.3.0）**　当 `dk mcp --help` 包含 `--no-space-management` 时，受信客户端只需 `"args": ["mcp"]`。**升级前检查已有配置**，裸命令现在允许检索默认库和所有活动命名空间、指定目标提交，并创建、改名、归档和恢复命名空间。保留旧版默认库只读范围请用 `--default`。禁用空间管理用 `--no-space-management`，全库只读用 `--read-only`。个人空间始终排除。下方单空间示例也适用于正式版 v1.2.0。[迁移与权限](docs/agents.md#统一知识中心)

MCP 初始化响应中的 `instructions` 会随连接权限变化。只读连接提示先调用 `get_context` 并核验引用。Agent 默认使用 DayKnow 作为长期知识库。在可写连接中，Agent 自动保存经过验证、可复用的知识时用 `owner=agent`，用户明确要求保存或记住时用 `owner=user`。跳过日常进度和推测，遵守用户不保存的要求。先用 `search_knowledge` 查重，新增用 `propose_knowledge`，纠正已有结论用 `propose_update`。客户端决定是否遵循指引。发布可能触发已授权的向量化，查询权限与写入后的索引策略分别控制。

执行 `dk init` 后，若只开放已有项目（缺少时先运行 `dk space create dayknow`），在任意支持 MCP stdio 的客户端添加本地服务。将命令设为 `dk`，参数设为 `mcp --space dayknow`。客户端负责启动服务，无需在终端单独运行。使用 `mcpServers` 的客户端可合并以下配置。

```json
{
  "mcpServers": {
    "dayknow": {
      "command": "dk",
      "args": ["mcp", "--space", "dayknow"]
    }
  }
}
```

示例允许读取与提交。将 `dayknow` 参数换成目标空间名，仅读取时在参数列表末尾添加 `"--read-only"`。如果客户端找不到 `dk`，将 `command` 换成 `command -v dk` 输出的绝对路径。重启客户端后检查工具列表中的 `get_context`。[其他配置格式与排错](docs/agents.md#mcp-stdio)

将 [dayknow 目录](skills/dayknow) 整体复制到 Agent 的技能目录，包含 [Skill 入口](skills/dayknow/SKILL.md) 和[中文说明](skills/dayknow/SKILL.zh.md)。Go 1.25+ 项目可导入 `github.com/sanm00/dayKnow`，参考 [DevFlow 示例](examples/devflow/context.go) 和 [SDK、CLI、MCP 契约](docs/api.md)。SDK 不包含人工审批接口。

[更新记录](CHANGELOG.md) · [开发计划](ROADMAP.md) · [源码研究](docs/research.md) · [产品草案](docs/product.md) · [架构草案](docs/architecture.md)

### Agent 检索偏好

`agent.retrieval` 默认使用 `smart`，也可固定为 `keyword`、`hybrid` 或 `rerank`。配置本身不会触发外发。仅在用户允许发送本次任务查询时加 `--use-policy`。重排还需片段单独授权。

```sh
dk config agent.retrieval smart
dk context "SQLite" -space web --use-policy --json
```

## 社区与许可

[贡献指南](CONTRIBUTING.md)介绍了如何运行测试和提交 PR。缺陷与功能建议请提交到 [Issues](https://github.com/sanm00/dayKnow/issues)。安全问题请[私下报告](SECURITY.md)。参与协作时请遵守[行为准则](CODE_OF_CONDUCT.md)。

DayKnow 采用 [MIT 许可证](LICENSE)。分发副本或代码的重要部分时，请保留版权和许可声明。第三方依赖遵循各自的许可证。

### 本地检索回归

普通关键词搜索在前 40 个候选中结合标题与 Markdown 章节排序，合并仅在普通段落空行、换行格式和行尾空白上有差异的副本。`--explain` 逐条标注字面匹配位置（JSON 的 `matches`），不代表模型置信度。用 `--exact` 查看原始严格匹配，或指定 `-space` 确认来源。`go test ./internal/store -run TestManualRetrieval -count=1 -v` 会把中英文手册载入临时库，比较 12 个问题的前五命中数和平均倒数排名，全程离线。

### 增量同步与查重

每个目标空间保存一份同步计划，按需执行。变更按写入策略处理，源文件删除后保留原笔记。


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

[SDK 适配示例](examples/devflow/memory.go)跨指定空间读取已发布的任务引用，向选定的单个空间提交笔记。执行 `go test ./examples/devflow -run TestTaskMemory -v` 离线验证。

### 对比本地检索模式

基线脚本同时运行 `keyword`（基础 BM25）和 `guided`（本地 CLI 排序）。`--docs` 在临时库离线评测中英文手册，禁止远程调用。指定 `--compare` 和 JSON 输出时自动生成同名 Markdown 报告，请使用新文件名。质量检查覆盖 Recall、MRR 和 Top1，追加 `--max-p95-increase 25` 可限制 P95 增幅不超过 25%。旧报告没有 Guided 时只对比共有模式。手册内容变化后需重新建立基线。

```sh
./scripts/benchmark.sh --docs --k 5 --output manuals.json
./scripts/benchmark.sh --docs --k 5 --compare manuals.json --check-regression --output manuals-next.json
```

运行 `./scripts/benchmark.sh --synthetic --size 100` 在临时库评测 312 道有答案题和 24 道无答案题。另支持 1,000 和 10,000 篇规模。详见[评测说明](docs/benchmark.md#合成评测)和[本轮对比](reports/README.md)。

## Smart 智能检索

`--smart` 先做本地检索。证据不足或需要比较时，只有 `remote.enabled` 已开启且存在已授权向量，才可能发送原始查询做向量化。重排还需要至少两个单独获准的候选片段，关键词和向量首选相同时跳过。范围包含私人笔记、带双引号或反引号、识别为敏感的查询都只走本地。用 `--keyword` 可强制本地检索。

```sh
dk search "SQLite" -space web --smart --explain
dk config search.mode smart
dk search "SQLite" -space web --explain
dk search "SQLite" -space web --keyword
```

写入笔记时加 `--tags sensitive`，即使已授权也跳过远程向量化和重排，本地仍可搜索。检测到敏感查询时只在本地检索。获授权的文档会先替换检测到的敏感值，再生成远程请求。检测可能遗漏，保密查询请加 `--keyword`。

用 `--explain` 看到“请求 smart · 实际 keyword”表示 Smart 已生效，本次选择了本地检索。JSON 中的 `meta.decision.reason` 会说明原因，`protected_tag` 表示按保护标签筛选，`sensitive` 表示查询疑似敏感，`remote_disabled` 表示远程服务已关闭。

Smart 在本地回答问题时，若首条摘录提到了 API，可能在结果末尾补充同一笔记、同一版本中其他章节的调用示例。仅在结果条数有余量时补充一条，JSON 用 `example_for` 标明对应的 API。静默输出和上下文引用只列一次该笔记。

保留 `--use-policy` 兼容旧脚本，Agent 与 MCP 的权限规则不变。`meta.decision` 包含选择原因、本地评分、请求次数、缓存命中和耗时。本地评分只衡量匹配程度。使用新文件名运行 `./scripts/benchmark.sh --routing --output smart.json` 可复现[离线评测](reports/README.md)。

## 按需重排和查询缓存

`--auto` 在有已授权文档向量时允许外发查询做向量化。关键词与向量首选相同，或获得重排授权的候选少于两篇时跳过重排。其他情况下可发送查询和获准片段。通过 `mode` 与 `warnings` 检查降级。普通搜索遵循 `search.mode`。

`--cache` 需配合向量、混合、重排、Auto 或 Smart 模式显式启用。在 index.sqlite 中保存查询摘要哈希与向量，按端点、模型、维度和所选空间隔离。哈希和向量也应妥善保护。有效期 24 小时，使用时清理过期项，全库至多 1,024 条。每次检索重新检查授权。基线脚本的查询复用机制独立。

```sh
dk search "SQLite" -space web --auto --cache --explain
dk stats --cache
dk stats --usage --embed-price 1 --rerank-price 2
dk cache clear
```

`dk stats --cache` 汇总有效条目及上次清理后的命中率。`dk cache clear` 清除全库查询向量与命中计数，保留文档向量。`--usage` 显示自启用计时以来的接口平均耗时。示例价格为同币种每百万 token 的假设单价。按接口类型汇总全部模型已报告的正用量估算，null 表示未定价或未知，实际费用请核对账单。

### Agent 接入验收

构建后执行 `python3 scripts/agent-check.py`，在临时库验收 MCP 跨会话流程。追加 `--clients codex claude` 可检查已安装客户端的连接。详见[验收和排障](docs/agents.md#agent-接入验收)。

### 文档检索验收

本地检索会结合 Markdown 章节和正文选择摘录。宽松匹配只有零散词语时可能返回空结果。需要检查原始严格匹配时可使用 `dk search QUERY --exact`。

在仓库根目录运行 `./scripts/benchmark.sh --documents accept --mode smart`。选择 `dev`、`accept` 或 `verify` 分别评测 66 道开发题、100 道验收题或 50 道复核题。省略 `--mode` 使用 Guided。两种模式均仅加载 28 篇 Markdown 文档，全程离线。用 `--output results.json` 保存逐题结果。未达标时命令以非零状态退出。详见[验收报告](reports/README.md)。
