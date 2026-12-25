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

## Install for the current user

Run `make install` in the repository root. Run it again to update `dk` from the checkout. Go selects the destination using `GOBIN` and `GOPATH`. To keep the same executable across GVM environments, choose a fixed directory.

```sh
GOBIN="$HOME/.local/bin" make install
export PATH="$HOME/.local/bin:$PATH"
dk --version
```

Add the `export` line to your shell startup file for new terminals. If the MCP client does not inherit your shell PATH, use the absolute path from `command -v dk` in its [configuration](agents.en.md#mcp-stdio).

## Homebrew

This repository provides the source formula outside Homebrew Core. Install it via a local tap using a checkout with access to the upstream Git repository.

```sh
brew tap-new local/dayknow
cp Formula/dayknow.rb "$(brew --repository local/dayknow)/Formula/dayknow.rb"
brew install local/dayknow/dayknow
brew test local/dayknow/dayknow
```

## Downloads and checksums

Download the archive for your platform and `SHA256SUMS` from [GitHub Releases](https://github.com/sanm00/dayKnow/releases). The workflow builds Linux and macOS (darwin) archives for amd64 and arm64, including dk, both READMEs, docs, skills and examples. Archives are unsigned and macOS builds are not notarized.

With all four archives in the download directory, verify them together.

```sh
shasum -a 256 -c SHA256SUMS
```

Verify the checksums against a trusted source. For a single downloaded archive,
compare its `shasum -a 256` output with the corresponding entry. Extract only
the matching archive into a fresh directory, then place dk on PATH.
For example, on Linux x86-64 run the following from the download directory.

```sh
stage=$(mktemp -d)
tar -xzf dayknow_1.4.0_linux_amd64.tar.gz -C "$stage"
mkdir -p "$HOME/.local/bin"
install -m 755 "$stage/dk" "$HOME/.local/bin/dk"
"$HOME/.local/bin/dk" --version
```

## Release with GitHub Actions

1. Merge the candidate code and documentation into `main`. Open **Actions → Release → Run workflow**, select `main` and enter the `version` from `dayknow.go`, such as `1.4.0`, without a leading `v`.
2. Leave `publish` unchecked to rehearse. Review the test and distribution results. The archives and checksums are available under Artifacts for seven days. A rehearsal creates no tag or release.
3. Complete the real project checks in the [roadmap](../ROADMAP.en.md). Remove the unreleased markers from both changelogs so the release heading reads `## 1.4.0`. Merge into `main`, run Release again, confirm the version and check `publish`. This run repeats the checks on its own commit. On success it creates the `v1.4.0` tag and a GitHub Release with all four archives and `SHA256SUMS`. No local packaging or advance tagging is needed.

### Distribution checks

Release reuses CI and Distribution checks. CI runs tests, static checks, smoke tests, race detection and offline retrieval evaluation on Linux and macOS. Ubuntu builds the archives once. Both runners verify the same filenames, contents and SHA-256 digests and run the binary matching their architecture. The upgrade script checks a legacy global draft, configuration, backup and restore in a temporary library. macOS also checks the Homebrew formula syntax. Publishing leaves the formula pinned to 1.0.0.

Only the publish job requests `contents: write`. Consider restricting the `release` environment to `main` and setting required reviewers. An existing tag blocks creation. If uploading fails after tagging, check the tag target and release draft first. Complete the release with the verified artifacts from that run and recheck the digests. Keep public tags unchanged.
