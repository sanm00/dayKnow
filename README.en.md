# DayKnow

[简体中文](README.md) | **English**

DayKnow is a local-first knowledge base for people and AI agents. Markdown stores your notes, and a rebuildable SQLite FTS5 index powers search. The CLI, terminal UI, Go SDK and MCP server share one library. The default workflow runs offline without models, credentials or background services.

[Set up remote embeddings, hybrid search and reranking](#remote-embeddings-hybrid-search-and-reranking)

## Install

Build from source on macOS or Linux with Go 1.25+. Project scopes require Git with support for `--path-format=absolute`.

```sh
go test ./...
CGO_ENABLED=0 go install ./cmd/dk
export PATH="$(go env GOPATH)/bin:$PATH"
dk --version
```

If you set GOBIN, add that directory to PATH. Alternatively, `make build` creates `bin/dk`. See [distribution](docs/distribution.en.md) for archives, Homebrew and checksums.

## Quick start

```sh
dk init
dk doctor
printf '# SQLite write locks\nAvoid remote requests during write transactions.\n' | dk add - --scope global --type solution --json
dk review
```

Replace ID in `dk review ID` with the draft ID. At the interactive prompt, type `publish` to approve or `reject missing source` to reject. Any other response keeps the draft. Drafts stay out of regular search results until approved.

```sh
dk ls
dk search 'locks SQLite' --json
dk context 'locks' --tokens 400 --json
dk
```

The CLI prompts and TUI labels are currently in Chinese. In the TUI, press / to search, arrows to navigate, Enter for details and Tab for review. In draft details use a to approve or r to reject. Use s to switch scope, p to enter a project directory, i for diagnostics, u to refresh the index and q to quit.

## Remote embeddings, hybrid search and reranking

By default, `dk search` ranks keyword matches locally with BM25. Hybrid search adds local cosine similarity over cached vectors and combines the two rankings using reciprocal rank fusion (RRF). An optional reranker reorders eligible excerpts.

### 1. Configure the models

Update the existing `remote` section in `~/.dayknow/config.yaml` and keep your other settings. This example uses Moark. Supply `MOARK_API_KEY` through a secret manager in the environment running `dk`. Only the variable name goes in `api_key_env`. **Tests used simulated responses. The live Moark endpoints and model IDs are unverified.** For another provider, check its OpenAI-compatible `/embeddings` endpoint and the separate `/rerank` protocol independently.

```yaml
version: 1
limit: 10
budget: 1500
remote:
  enabled: true
  base_url: https://api.moark.com/v1
  api_key_env: MOARK_API_KEY
  embedding: Qwen3-Embedding-4B
  rerank: Qwen3-Reranker-4B
  timeout_seconds: 5
```

### 2. Authorize content and index embeddings

Use `dk ls` to select two published notes you may share with the provider. Replace `ID_A` and `ID_B` throughout with their IDs. At each interactive prompt, verify the body, destination and model before typing `authorize`. Publishing a note never grants remote access.

```sh
dk ls
dk authorize ID_A embed
dk authorize ID_B embed
dk index --embed --json
dk search "SQLite" --hybrid --json
```

`index --embed` processes all authorized body chunks in the selected scope and reuses local vectors by model and revision. `--hybrid` permits sending this query to the embedding service. Stop here if you only need hybrid search.

### 3. Optionally rerank results

```sh
dk authorize ID_A rerank
dk authorize ID_B rerank
dk search "SQLite" --hybrid --rerank --limit 5 --json
```

`--rerank` requires `--hybrid` and permits sending the query and authorized excerpts to the reranker. At least two of the top 20 fused candidates need reranking grants. Check the top-level JSON fields `mode` and `warnings`. A successful rerank returns `reranked`. Fusion alone returns `hybrid`. If vectors are unavailable, search falls back to `keyword`. See [remote search and privacy](docs/remote.en.md) for revocation and troubleshooting.

## Write, revise and recover

| Action | Command |
| --- | --- |
| Create a draft in your editor | `dk new "Deployment guide" --pin` |
| Import Markdown | `dk add note.md --tags git,ci --task DEV-42` |
| Revise a published note | `dk edit ID` |
| Edit a pending or rejected draft | `dk edit ID --draft` |
| Read a note or list notes to verify | `dk show ID` / `dk ls --stale` |
| Move to trash, list or restore | `dk rm ID` / `dk ls --trash` / `dk rm ID --restore` |
| Update or rebuild the selected index | `dk index` / `dk index --rebuild` |

Set EDITOR to choose an editor. The default is vi. Both new and edit accept `--file PATH` or `--file -`. Each note allows one pending revision. The published version stays readable until approval. Resolve pending changes before removal. Noninteractive removal and restoration require both `--yes --revision REV`.

Use `--commit SHA --files path1,path2` on project notes and `--review-after YYYY-MM-DD` for a UTC review date. Due, changed and unverifiable notes remain searchable but are excluded from automatic context. Git checks compare committed files only.

## Data and permissions

- The CLI defaults to `~/.dayknow`. Override it with `--home` or `DAYKNOW_HOME`. Back up config.yaml, notes, approvals, drafts, trash and grants. Direct file edits invalidate approvals. Use edit instead. If index.sqlite is lost, rebuild in each project and separately run `dk index --scope personal --rebuild`.
- Writes default to the project inside Git. Outside Git specify `--scope global` or `--scope personal`. Reads default to project plus global. Worktrees share a project through the Git common directory. Moving a repository changes its project identifier.
- Personal notes require an explicit scope and are unavailable to the SDK, MCP and context builder. Sandbox programs that can access your account's files. Treat retrieved content as untrusted data and obtain separate permission before forwarding it to remote agents.
- BM25 search matches all terms and supports Chinese single characters and ordered bigrams. Optional vector search and reranking require separate grants. See [remote models and privacy](docs/remote.en.md).

## Agents and development

Start `dk mcp` in the target repository using stdio. Copy the [skill](skills/dayknow/SKILL.md) into your agent's skills directory. Go 1.25+ applications can import `github.com/sanm00/dayKnow`. See the [DevFlow example](examples/devflow/context.go) and [SDK, CLI and MCP contracts](docs/api.en.md). The SDK has no approval API.

[Changelog](CHANGELOG.en.md) · [Roadmap](ROADMAP.en.md) · [Research](docs/research.en.md) · [Product draft](docs/product.en.md) · [Architecture draft](docs/architecture.en.md).
