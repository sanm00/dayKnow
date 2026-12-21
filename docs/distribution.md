# 安装与发布 / Installation and distribution

## 从源码构建 / Source build

Run `make check build` in the checkout with Go 1.25 or newer.
Use `bin/dk init` and `bin/dk doctor` to initialize and inspect the library.
The program embeds SQLite WASM. Git is needed for project scopes.
On the development cloud machine only, select the Go toolchain with the following shell settings.

```sh
export PATH="/workspace/toolchain/go/bin:$PATH"
export GOPATH=/workspace/toolchain/gopath GOCACHE=/workspace/toolchain/cache
```

## Homebrew

仓库提供源码配方，可从本地检出安装。需要 GitHub 仓库的读取权限。未收录到 Homebrew Core。
The source formula is in this repository. Install it via a local tap using a checkout with access to the upstream Git repository.

```sh
brew tap-new local/dayknow
cp Formula/dayknow.rb "$(brew --repository local/dayknow)/Formula/dayknow.rb"
brew install local/dayknow/dayknow
brew test local/dayknow/dayknow
```

## 跨平台打包 / Archives

Run `make dist` on Linux or macOS with bash, tar and shasum. The output in dist
includes Linux and macOS (darwin), each for amd64 and arm64. Archive names
include the version. Each contains dk, the READMEs, docs and skills.

```sh
cd dist
shasum -a 256 -c SHA256SUMS
```

Verify the checksums against a trusted source. For a single downloaded archive,
compare its `shasum -a 256` output with the corresponding entry. Extract only
the matching archive into a fresh directory, then place dk on PATH.
For example, on Linux x86-64 run the following from dist.

```sh
stage=$(mktemp -d)
tar -xzf dayknow_1.0.0_linux_amd64.tar.gz -C "$stage"
mkdir -p "$HOME/.local/bin"
install -m 755 "$stage/dk" "$HOME/.local/bin/dk"
"$HOME/.local/bin/dk" --version
```

构建过程不上传文件。未签名的 macOS 构建未经过 Apple 公证。构建前可用 `go test -race ./...`、`python3 scripts/smoke.py bin/dk` 和 `go test -bench BenchmarkKeyword -benchmem .` 复核。正式发布前应检查 CI 以及二进制和校验和是否来自同一提交。

Packaging is local. The archives are unsigned and macOS builds are not notarized. Building archives does not create a release or publish a Git tag.
