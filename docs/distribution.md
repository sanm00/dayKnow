# 安装与发布

**简体中文** | [English](distribution.en.md)

## 从源码构建

在检出目录中使用 Go 1.25 或更高版本执行 `make check build`。用 `bin/dk init` 初始化，执行 `bin/dk doctor` 检查知识库。程序内置 SQLite WASM，项目范围需要 Git。仅在本项目的开发云机中，先用以下设置选择 Go 工具链。

```sh
export PATH="/workspace/toolchain/go/bin:$PATH"
export GOPATH=/workspace/toolchain/gopath GOCACHE=/workspace/toolchain/cache
```

## 安装到当前用户的命令目录

在仓库根目录运行 `make install`。再次执行即可用当前源码更新 `dk`。安装路径遵循 Go 的 `GOBIN` 和 `GOPATH` 设置。切换 GVM 环境后仍想共用同一份程序时，可以指定固定目录。

```sh
GOBIN="$HOME/.local/bin" make install
export PATH="$HOME/.local/bin:$PATH"
dk --version
```

如需在新终端中生效，将上面的 `export` 加入 Shell 启动文件。如果 MCP 客户端未继承终端的 PATH，请将 `command -v dk` 输出的绝对路径填入[客户端配置](agents.md#mcp-stdio)。

## Homebrew

仓库提供源码配方，未收录到 Homebrew Core。以下命令通过本地 tap 安装，要求能读取上游 Git 仓库。

```sh
brew tap-new local/dayknow
cp Formula/dayknow.rb "$(brew --repository local/dayknow)/Formula/dayknow.rb"
brew install local/dayknow/dayknow
brew test local/dayknow/dayknow
```

## 下载与校验

从 [GitHub Releases](https://github.com/sanm00/dayKnow/releases) 下载对应版本的归档和 `SHA256SUMS`。流水线为 Linux 和 macOS（darwin）分别提供 amd64、arm64 两种构建。归档包含 dk、中英文 README、docs、skills 和示例。归档未签名，macOS 构建未经过 Apple 公证。

下载全部四份归档后，在下载目录执行以下校验。

```sh
shasum -a 256 -c SHA256SUMS
```

请从可信来源获取校验值。若只下载了一个包，用 `shasum -a 256` 计算摘要并与对应记录比对。将适用于本机的包解压到新目录，再将 dk 放入 PATH。以下示例在 Linux x86-64 的下载目录执行。

```sh
stage=$(mktemp -d)
tar -xzf dayknow_1.3.0_linux_amd64.tar.gz -C "$stage"
mkdir -p "$HOME/.local/bin"
install -m 755 "$stage/dk" "$HOME/.local/bin/dk"
"$HOME/.local/bin/dk" --version
```

## 通过 GitHub Actions 发版

1. 合并待发布的代码和文档到 `main`。进入 **Actions → Release → Run workflow**，选择 `main`，在 `version` 填写与 `dayknow.go` 一致的版本号，例如 `1.3.0`，不带 `v`。
2. 保持 `publish` 未勾选进行演练。检查测试和分发验证结果，可从该次运行的 Artifacts 下载归档和校验文件，保留 7 天。演练不创建标签或 Release。
3. 完成[路线图](../ROADMAP.md)中的真实项目验收。在两份更新记录中将本版标题改为 `## 1.3.0`，去掉未发布标记，合并到 `main`。再次运行 Release，核对版本并勾选 `publish`。本次运行会重新检查该提交，成功后创建 `v1.3.0` 标签和 GitHub Release，附上四份归档和 `SHA256SUMS`。无需本地打包或预先打标签。

### 发布前检查

Release 复用 CI 和 Distribution checks。CI 在 Linux 和 macOS 运行测试、静态检查、冒烟测试、竞态检测和离线检索评测。分发流程在 Ubuntu 上只构建一次，两台测试机校验同一批归档的文件名、内容和 SHA-256，并运行匹配本机架构的程序。升级脚本在临时库检查旧版全局草稿、配置、备份和恢复。macOS 另检查 Homebrew 配方语法。配方仍锁定 1.0.0，发版不会更新配方。

仅发布任务需要 `contents: write`。建议在仓库的 `release` 环境限制仅允许 `main` 部署，并按需配置审批人。已有同名标签会阻止创建。若标签创建后上传失败，请先检查标签指向和 Release 草稿，使用该次运行已验证的产物补齐文件并核对校验和，避免移动已公开的标签。
