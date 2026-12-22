# 安装与发布

**简体中文** | [English](distribution.en.md)

## 从源码构建

在检出目录中使用 Go 1.25 或更高版本执行 `make check build`。用 `bin/dk init` 初始化，执行 `bin/dk doctor` 检查知识库。程序内置 SQLite WASM，项目范围需要 Git。仅在本项目的开发云机中，先用以下设置选择 Go 工具链。

```sh
export PATH="/workspace/toolchain/go/bin:$PATH"
export GOPATH=/workspace/toolchain/gopath GOCACHE=/workspace/toolchain/cache
```

## Homebrew

仓库提供源码配方，未收录到 Homebrew Core。以下命令通过本地 tap 安装，要求能读取上游 Git 仓库。

```sh
brew tap-new local/dayknow
cp Formula/dayknow.rb "$(brew --repository local/dayknow)/Formula/dayknow.rb"
brew install local/dayknow/dayknow
brew test local/dayknow/dayknow
```

## 跨平台打包

在安装了 bash、tar 和 shasum 的 Linux 或 macOS 上运行 `make dist`。dist 目录包含 Linux 和 macOS（darwin）的 amd64、arm64 四种构建。压缩包文件名包含版本号，包内有 dk、中英文 README、docs 和 skills。

```sh
cd dist
shasum -a 256 -c SHA256SUMS
```

请从可信来源获取校验值。若只下载了一个包，用 `shasum -a 256` 计算摘要并与对应记录比对。将适用于本机的包解压到新目录，再将 dk 放入 PATH。以下示例在 Linux x86-64 的 dist 目录执行。

```sh
stage=$(mktemp -d)
tar -xzf dayknow_1.1.0_linux_amd64.tar.gz -C "$stage"
mkdir -p "$HOME/.local/bin"
install -m 755 "$stage/dk" "$HOME/.local/bin/dk"
"$HOME/.local/bin/dk" --version
```

打包仅在本地执行，不上传文件、不创建 Release 或 Git 标签。归档未签名，macOS 构建未经过 Apple 公证。发布前用 `go test -race ./...`、`python3 scripts/smoke.py bin/dk` 和 `go test -bench BenchmarkKeyword -benchmem .` 复核。检查 CI，并确认二进制和校验和来自同一提交。

## 发布前检查

在包含 Homebrew 配方锁定提交的完整 Git 检出中运行。升级脚本使用临时库检查旧版全局草稿、配置、备份和恢复。打包脚本只收集 Git 跟踪的文档、技能和示例。检查脚本核对四份 SHA-256、压缩包内容并运行与当前机器匹配的二进制。

```sh
make check build
./scripts/upgrade-check.sh
make dist
./scripts/check-dist.sh
```

GitHub Actions 的 Distribution checks 工作流仅使用仓库读取权限。可手动启动，打包相关文件推送到 main 时也会触发。在 macOS 上额外检查配方语法。配方仍锁定 1.0.0。发布前需另行确认安装、签名、版本和校验值。
