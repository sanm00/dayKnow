# DayKnow

[简体中文](README.md) | **English**

DayKnow is a local knowledge base for people and AI agents. In this offline prototype, the Go SDK and the `dk` CLI share the same Markdown storage and SQLite FTS5 search engine. No model, API key, or background service is required.

## Installation

Run these commands from the repository root with Go 1.25 or later. The binary includes SQLite. Project-scoped notes require a version of Git that supports `--path-format=absolute`.

```sh
go test ./...
CGO_ENABLED=0 go install ./cmd/dk
```

Add the directory where Go installs binaries to your `PATH`. The project's development cloud machine already has `dk` installed. To rebuild on that machine, select its Go toolchain before running the commands above.

```sh
export PATH="/workspace/toolchain/go/bin:$PATH"
export GOPATH=/workspace/toolchain/gopath GOCACHE=/workspace/toolchain/cache
```

## First use

```sh
dk init
dk doctor
printf '# SQLite write locks\nAvoid remote requests during write transactions.\n' | dk add - --scope global --type solution --json
dk review
```

Copy the draft ID from the list and replace `ID` in `dk review ID`. Review the text in an interactive terminal and type `publish` to approve it. Any other input keeps the draft. Use `dk review ID --json` for read-only access. After publishing, try these commands.

```sh
dk ls
dk search 'locks SQLite' --json
dk context 'locks' --budget 1000 --json
dk index --rebuild
```

- `dk add note.md` copies a file into a new draft. The first line supplies the default title. Override it with `--title`. DayKnow preserves the imported content after its own metadata. Each import creates a separate draft.
- Inside a Git repository, writes default to the `project` scope. DayKnow hashes the normalized path of the Git common directory, so worktrees share notes. Moving the repository changes its project ID. Outside a repository, specify a scope when writing.
- Reads include the current project and the `global` scope by default. Use `dk show ID` to read a note. Personal notes require `--scope personal` and are unavailable through the SDK or context builder. Scope filters cannot prevent programs running under the same user account from reading files directly.
- `dk search` ranks documents with BM25. Chinese queries support single characters and match consecutive character pairs in order. All query terms must match. The JSON `data` array includes IDs, revisions, and snippets. Context budgets count Unicode code points. Without a query, `dk context` reads project notes first, then global notes, in filename order within each scope.
- Data lives in `~/.dayknow` by default. Set `--home` or `DAYKNOW_HOME` to change the CLI location. Back up `config.yaml`, `notes`, `approvals`, and `drafts`. DayKnow skips published notes whose contents no longer match the approved hash. To revise a note, submit a new draft with `dk add`. Direct edits cannot yet be submitted for review.
- `dk index` updates changed documents in the selected scope. If you lose `index.sqlite`, run `dk index --rebuild` in each project and rebuild personal notes separately with `dk index --scope personal --rebuild`. The embedded SQLite WASM driver takes some time to initialize on first connection.

## Go SDK

Import `github.com/sanm00/dayKnow` in Go applications such as DevFlow. This development version is unpublished. Use a Go workspace for local development across repositories. This example reads an initialized library.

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
        Task: "locks", Budget: 1500,
    })
    return result.Markdown, err
}
```

Use `dk.Init(ctx, opts)` to initialize a library. Set `Options.Home` explicitly for a custom data directory. The client supports `List`, `Get`, `Search`, `BuildContext`, and `Propose`. The SDK does not expose approval operations. Treat retrieved notes as untrusted reference material and check authorization before sending them to a remote agent.

## Roadmap

The following documents are in Chinese and include planned features. The current prototype does not yet support a TUI, MCP, vector search, reranking, revisions, deletion, expiration checks, or automated authorization for sending data to remote services.

- [Reference project research](docs/research.md)
- [Product design draft](docs/product.md)
- [Architecture draft](docs/architecture.md)
