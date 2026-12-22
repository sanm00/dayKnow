# Installation and distribution

[简体中文](distribution.md) | **English**

## Source build

Run `make check build` in the checkout with Go 1.25 or newer.
Use `bin/dk init` and `bin/dk doctor` to initialize and inspect the library.
The program embeds SQLite WASM. Git is needed for project scopes.
On the development cloud machine only, select the Go toolchain with the following shell settings.

```sh
export PATH="/workspace/toolchain/go/bin:$PATH"
export GOPATH=/workspace/toolchain/gopath GOCACHE=/workspace/toolchain/cache
```

## Homebrew

This repository provides the source formula outside Homebrew Core. Install it via a local tap using a checkout with access to the upstream Git repository.

```sh
brew tap-new local/dayknow
cp Formula/dayknow.rb "$(brew --repository local/dayknow)/Formula/dayknow.rb"
brew install local/dayknow/dayknow
brew test local/dayknow/dayknow
```

## Archives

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
tar -xzf dayknow_1.1.0_linux_amd64.tar.gz -C "$stage"
mkdir -p "$HOME/.local/bin"
install -m 755 "$stage/dk" "$HOME/.local/bin/dk"
"$HOME/.local/bin/dk" --version
```

Before release, run `go test -race ./...`, `python3 scripts/smoke.py bin/dk` and `go test -bench BenchmarkKeyword -benchmem .`. Verify CI and make sure the binaries and checksums come from the same commit.

Packaging is local. The archives are unsigned and macOS builds are not notarized. Building archives does not create a release or publish a Git tag.

## Distribution checks

Use a full checkout containing the Homebrew-pinned revision. The upgrade script checks a legacy global draft, configuration, backup and restore in a temporary library. Packaging selects tracked documentation, skills and examples. The archive check verifies four SHA-256 digests and archive contents and runs the native binary.

```sh
make check build
./scripts/upgrade-check.sh
make dist
./scripts/check-dist.sh
```

The Distribution checks workflow has read-only repository permissions. Trigger it manually or by pushing packaging changes to main. macOS additionally checks formula syntax. The formula remains pinned to 1.0.0. Confirm installation, signing, version and checksums separately before publication.
