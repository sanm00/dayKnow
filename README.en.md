# DayKnow

[简体中文](README.md) | **English**

[![CI](https://github.com/sanm00/dayKnow/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/sanm00/dayKnow/actions/workflows/ci.yml)
[![Go 1.25+](https://img.shields.io/badge/Go-1.25%2B-00ADD8)](https://go.dev/dl/)
[![MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

DayKnow is a local-first knowledge base for people and AI agents. Markdown stores your notes, and a rebuildable SQLite FTS5 index powers search. The CLI, terminal UI, Go SDK and MCP server share one library. The default workflow runs offline without models, credentials or background services.

[CLI reference](docs/cli.en.md) · [Quick start](#quick-start) · [Spaces](#choose-a-space) · [Bulk import](#import-markdown-in-bulk) · [Contribute](CONTRIBUTING.en.md) · [Set up remote embeddings, hybrid search and reranking](#remote-embeddings-hybrid-search-and-reranking)

## Install

### Download [v1.6.0](https://github.com/sanm00/dayKnow/releases/tag/v1.6.0) (recommended)

No Go toolchain is required. Choose the archive for your platform and verify it with [SHA256SUMS](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/SHA256SUMS). Extract `dk` into a directory on PATH, or expand the commands below to install it automatically.

| | Apple Silicon / ARM64 | Intel / AMD64 |
| --- | --- | --- |
| macOS | [darwin-arm64](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/dayknow_1.6.0_darwin_arm64.tar.gz) | [darwin-amd64](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/dayknow_1.6.0_darwin_amd64.tar.gz) |
| Linux | [linux-arm64](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/dayknow_1.6.0_linux_arm64.tar.gz) | [linux-amd64](https://github.com/sanm00/dayKnow/releases/download/v1.6.0/dayknow_1.6.0_linux_amd64.tar.gz) |

<details>
<summary>Detect the platform, verify the archive and install to ~/.local/bin</summary>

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

After installation, run these commands. Add the first line to `~/.zshrc` or `~/.bashrc` for new terminals.

```sh
export PATH="$HOME/.local/bin:$PATH"
dk --version
```

### Install with Go

With Go 1.25+, install a specific release without cloning the repository.

```sh
CGO_ENABLED=0 go install -trimpath github.com/sanm00/dayKnow/cmd/dk@v1.6.0
```

For development, install the current checkout. If you already have the repository, run `make install` from its root.

```sh
git clone https://github.com/sanm00/dayKnow.git
cd dayKnow
make install
```

Both methods use `go install`. Add `GOBIN` to PATH, or use the `bin` directory under the first `GOPATH` entry if `GOBIN` is unset. For a local build only, run `make build` to create `bin/dk`.

### Upgrade and verify

Use the same installation method to replace the executable at the same path. Keep `~/.dayknow`. Check the path with `command -v dk`, then run `dk --version` and `dk doctor`. Restart connected MCP clients. Ordinary writes publish automatically by default after an upgrade. Run `dk config review.mode manual` to require individual approval. See the [changelog](CHANGELOG.en.md).

Releases are published through [GitHub Actions](docs/distribution.en.md#release-with-github-actions). The pinned Homebrew 1.0.0 formula predates bulk import. Install v1.6.0 above to use `dk import`. Selecting a Git path requires Git with `--path-format=absolute` support. See [installation and distribution](docs/distribution.en.md).

**Upgrade notice**  The new default is `index.embedding.mode=smart`. With remote access and existing space embedding grants, future publications may send content and incur charges. To keep manual indexing, run `dk config index.embedding.mode manual` after upgrading and before writing or syncing.

**MCP upgrade notice**  In v1.6.0, `propose_knowledge` defaults to `owner=agent`. Pass `owner=user` when saving at the user’s request. Restart MCP clients and update any installed DayKnow skills. By default, `dk mcp` reads and writes default storage and all active named spaces and can manage named spaces. To keep the earlier read-only scope, switch to `dk mcp --default` before upgrading. See [migration instructions](docs/agents.en.md#knowledge-hub) and [release notes](CHANGELOG.en.md#160).

## Quick start

`dk init` creates `config.yaml` and `index.sqlite` in `~/.dayknow/` by default. Running it again preserves existing settings and notes. Initialization imports no files and makes no model requests.

For the [recommended configuration](examples/config.yaml), use `smart` for review, embedding, search and Agent retrieval. Apply the settings below to an existing library only if you want to change its policies. If remote access is already enabled, Smart search may send queries and authorized excerpts.

```sh
dk init
dk doctor
dk config review.mode smart
dk config index.embedding.mode smart
dk config search.mode smart
dk config agent.retrieval smart
printf '# SQLite write locks\nAvoid remote requests during write transactions.\n' | dk add - --default --type solution --json
```

For pending submissions, replace ID in `dk review ID` with the draft ID. At the interactive prompt, type `publish` to approve or `reject missing source` to reject. Any other response keeps the draft. Drafts stay out of regular search results until approved.

After a write, the CLI shows the review state and next command. In JSON and MCP receipts, `review_required=true` means this revision still needs human approval. Check `next_action` for `await_human_review` or `revise_and_resubmit`. Only `status=published` confirms publication of this revision.

```sh
dk ls
dk search 'locks SQLite' --json
dk context 'locks' --tokens 400 --json
dk
```

Run `dk` to open the TUI. CLI prompts and TUI labels are in Chinese. The default view includes user-owned and unassigned notes across active spaces. Use / for local search, arrows to navigate, Enter to read, Esc to go back and Tab for review. Use p to select a space, o to change ownership filters, n to create, e to edit, A for archives, u to refresh the index, ? for help, : for commands and q to quit. See the [terminal guide](docs/cli.en.md#dk).

The TUI refreshes when another `dk` process or MCP updates the library. Press Ctrl+R for an immediate reload.

**Delete a note in the TUI**  Press `a` on the selected note, type `yes` and press `Enter` to archive it. Press `A` to open the archive, select the note and press `Enter` for details. Press uppercase `D` to review the impact, then type `yes` and press `Enter` to permanently delete it, or press `Esc` to cancel. Deletion cannot be undone.

Each list entry shows the title above the space and owner. After switching spaces, owners, review or archives, use ↑↓ immediately to select a note and update its preview. Press `p` and use ↑↓ to preview titles in each space, Enter to switch or Esc to cancel. Lists and previews appear side by side at 80 columns or more and stack on narrower screens. Local searches correct unambiguous spelling errors and prioritize introductory sections for “how to use” queries. Use `--exact` to skip rewriting or `--no-color` to disable highlighting. `dk search` now uses `search.mode` automatically. Older versions applied it only with `--use-policy`. Existing non-keyword preferences can now send queries when remote access is enabled. Use `--keyword` to keep a search local.

```sh
dk search "如何使用 DayKnow" --limit 3
dk stats --tags
dk stats --usage
dk context --task T42 --limit 3
dk export ./out --format json --tags guide --dry-run
```

`dk stats --usage` totals reported tokens across the library and distinguishes zero from missing counts. It is an estimate. Use `dk index -space web --embed --failed` to retry previously failed authorized batches. This may incur charges. Omit `--failed` to include unsent work.

In `dk stats --usage --json`, check `token_status` for each endpoint. `no_requests` means no calls, `unknown` means no valid counts, `reported_zero` means the recognized counts sum to zero, and `reported` indicates a positive sum. Zero does not establish that the service was free.

### Offline search and synonyms

When the original terms miss, local search tries identifier variants such as `readHTTPStatus` and `read_http_status`, common English inflections and bilingual technical vocabulary. The CLI, TUI, SDK `LocalSearch` and local agent retrieval share this behavior. Use `--exact` to skip expansion. SDK `Search` retains its keyword behavior.

```sh
dk config search.synonyms '[["编排","orchestration"],["构件","artifact"]]'
dk search "编排" -space web --keyword
dk config search.synonyms '[]'
```

Each update replaces the library's custom groups. An empty array clears them. Set up to 128 groups of 2–8 terms each. Each term contains 2–48 Han characters or ASCII letters and digits starting with a letter. No reindexing is needed. Restart existing MCP servers. Expansion is local and leaves remote queries unchanged.

### Inspect status and settings

`dk status` summarizes global and active project spaces. `dk stats` retains the detailed inventory. `dk doctor` checks configuration, SQLite and the global full-text index locally. Add `-space web` for a project. Configuration edits rewrite YAML. Use `dk auth login` for a local credential or supply an environment variable.

```sh
dk status
dk status -space web --json
dk config
dk config remote.timeout_seconds 30
dk config remote.enabled
```

## Choose a space

| Search | Included spaces |
|---|---|
| `dk search SQLite` | Default and all active named spaces, excluding personal |
| `dk search SQLite --global` | Same as above |
| `dk search SQLite --default` | Default only |
| `dk search SQLite --personal` | Personal only |
| `dk search SQLite -space web` | Only web |
| `dk search SQLite -space web -space api` | web and api |
| `dk search SQLite --default -space web` | Default and web |
| `dk search SQLite --default --personal` | Default and personal |
| `dk search SQLite --global --personal` | Global plus personal |

**Ownership and project bindings**  Keep project findings in the project even when independently reproducible. Reserve `default` for project-independent knowledge and preferences. For unbound projects, agents check active and archived spaces and ask about using, creating or binding a matching space. Pause writes until the destination is confirmed. Never fall back to `default`.

CLI lists and searches show your notes and unassigned legacy notes by default. Use `--owner user`, `--owner agent` or `--owner all` to filter explicitly. Reads still span default storage and active projects. Bindings select a destination for new notes and identify the checkout for local Git checks. Search scope stays the same.

For cross-directory Git checks, run `dk space repo remember` in an already bound checkout. The path stays local and out of backups and MCP responses. Use `dk space repo forget` there to remove it without changing the binding.

```bash
dk space create web                 # Only if the space does not exist
dk space bind web                   # Confirm once in the project directory
dk status --project --json
dk new "Release procedure"          # Yours, in web
dk new "Agent checklist" --owner agent
dk new "General preference" -s default
dk list -s web --owner all
```

Without a destination or binding, `new` (alias `create`) and `add` prompt in a terminal or return `space_required`. Scripts targeting shared storage should pass `--default`. Use `owner=agent` for verified, reusable findings the agent saves automatically and `owner=user` when the user explicitly asks to save or remember something. See [space selection](docs/cli.en.md#dk-space).

**Automatic saves require a value assessment.** For a new agent-owned finding, describe a specific future task, the action it changes and the knowledge missing from accessible documentation. Supply `value_assessment` to `propose_knowledge`. Missing assessments fail. Low-value findings return `skipped` without a draft. User requests, edits and rechecks do not require this field. See the [automatic save criteria](docs/agents.en.md#automatic-save-criteria).

```sh
dk import ./docs -space web --dry-run
dk import ./docs -space web
dk review -space web
# For pending items only, run dk review ID -space web
dk search "OAuth" -space web
dk search "OAuth" -space web -space api --default
dk context "OAuth" -space web -space api --json
```

Repeat `-space` for multiple projects. Add `--default` for default storage or `--personal` for private notes. Combine `--global` only with `--personal`. Enter `publish` to approve a draft. Use `dk review -space web --approve-all` and confirm only if you trust all listed CLI imports created in manual mode.

```sh
dk ls
dk search "SQLite" --global --personal
dk search "SQLite" -space web --default --limit 3
dk show ID -space web
```

## Space management and sync

An explicit bulk import can register a space name. Use `dk space` to list spaces, `dk space web` for details and `dk stats` for global and active space totals. If an older space shows only a hash, run `dk space claim web` with its original name.

```sh
dk import ./docs -space web --sync
dk review -space web --batch
dk import -space web --sync --dry-run
dk import -space web --sync
dk space rename web frontend
dk space frontend
```

Sync runs on demand. Each destination remembers its last successfully saved sources. Removing source files leaves notes intact. Batch review asks for each decision. `dk space archive frontend` prompts for the name before archiving. Undo it with `dk space unarchive frontend`. In the TUI press p and use the arrow keys to select a space.

Write `[[NOTE_ID]]` in a body and use `dk show ID -space frontend --links` to see references, backlinks and related notes. Protect `dk backup DIR` because it includes personal notes and grants. For bodies alone use `dk export DIR -space frontend`. See the [CLI reference](docs/cli.en.md).

## Publication policy

If `review.mode` is absent, new and upgraded libraries use `smart`. Check `dk config review.mode` or switch with `dk config review.mode smart`. Changes affect future writes across this library. Pending drafts retain their state.

| Mode | Publication behavior |
| --- | --- |
| `manual` | New notes and updates wait for human approval. |
| `smart` | Publish ordinary notes immediately. Hold protected tags, likely sensitive values, conflicting titles and agent edits to human-maintained notes for review. |
| `auto` | Publish valid submissions, including flagged content. Revision, pending draft and archive checks still apply. |

Import only trusted directories. Published notes become eligible for search and agent context immediately. Use `dk review` for pending items. Publication grants no outbound access. Existing space grants still apply to newly published notes. See [configuration, history and rollback](docs/cli.en.md#publication-policy).

Smart reuses duplicate receipts and keeps the original ID for eligible additions. Conflicting submissions leave the original visible and go to review. See [matching rules](docs/cli.en.md#publication-policy).

## Import Markdown in bulk

Import Markdown from Obsidian, project documentation or other trusted folders. Import preserves source files, runs offline by default and applies the publication policy. Run `dk init` first and replace the sample folder with your own.

```sh
dk import "$HOME/Knowledge" --default --tags imported --dry-run
dk import "$HOME/Knowledge" --default --tags imported --json
dk review --default
```

Inspect each draft with `dk review ID --default` and type `publish` to approve it. Combine inputs with `dk import ./docs ./README.md -space web`. For personal notes use `--personal` for both import and review.

| Goal | Option |
| --- | --- |
| Preview without writes | `--dry-run` reports projected counts |
| Scan only the top level | `--recursive=false`. By default DayKnow finds .md and .markdown recursively and skips dotfiles, hidden subdirectories, symlinks and the active library |
| Merge tags or override the type | `--tags go,sqlite --type guide`. Import reads title, tags and type from YAML front matter. The type flag takes precedence. The first level-one heading or filename supplies a missing title |
| Keep identical copies at different paths | `--dedup=false`. By default exact file bytes are deduplicated against drafts, published notes and archived notes within the destination scope |

**On subsequent runs**, unchanged files at the same path are skipped even if the tag flags change. Changes retain the same ID and create a draft revision only when review is required. If the source changes while a draft, rejected revision or archived note exists, DayKnow reports a conflict and preserves the existing copy. Removing a source file never deletes the managed copy. A new path counts as a new source.

With `--json`, `data` includes `created`, `revised`, `skipped`, `failed` and per-file `items`. Partial failures return exit code 1 and preserve successful writes. Check `items[].error`, fix the affected files and rerun the same command. Redact local paths before sharing output.

> Original front matter stays in the body. External files cannot set managed IDs, approval state or outbound grants. Check the body and front matter for sensitive data before enabling remote processing. Import does not watch directories or copy attachments.

## Remote embeddings, hybrid search and reranking

By default, `dk search` uses Smart and starts with local BM25 keyword ranking. Hybrid search adds local cosine similarity over cached vectors and combines the two rankings using reciprocal rank fusion (RRF). An optional reranker reorders eligible excerpts.

### 1. Configure the models

Update the existing `remote` section in `~/.dayknow/config.yaml` and keep your other settings. This example uses Moark. Only the variable name goes in `api_key_env`. Automated tests simulate responses. See the user-supplied [live baseline](docs/baseline.en.md). Set `base_url` to a custom HTTPS endpoint if needed. Embedding and reranking share the URL and key and use `/embeddings` and `/rerank` respectively. After changing the URL, review grants and rebuild the vector index.

```yaml
remote:
  enabled: true
  base_url: https://api.moark.com/v1
  api_key_env: MOARK_API_KEY
  embedding: Qwen3-Embedding-4B
  rerank: Qwen3-Reranker-4B
  timeout_seconds: 5
```

Check the endpoint first. A nonempty `MOARK_API_KEY` in the process environment takes priority and lets you skip login.

```sh
dk auth login       # Enter a hidden key to save or replace this library's credential
dk auth status      # Show the source, file state and remote setting
dk doctor           # Local checks
```

The CLI, TUI, SDK and MCP read the same library's `auth.json` per request. The default file is `~/.dayknow/auth.json`, stored in plaintext with mode `0600`. Programs with read access under your OS account can still obtain the key. The file is bound to the endpoint and variable name. Check changes before logging in again. Login leaves networking and outbound grants unchanged.

`dk auth logout` removes only this library's file credential. See [credential management](docs/cli.en.md#dk-auth).

### 2. Authorize content and index embeddings

**Optional space authorization for bulk imports.** Type `authorize` in the terminal only if the provider may receive the entire space’s current and future published content for embedding. Reranking requires separate grants. For existing published notes, follow authorization with `dk index -space web --embed`.

```sh
dk authorize -space web --embed
dk import ./docs -space web --sync --embed
dk review -space web --batch
dk stats -space web --json
dk import -space web --sync --embed
```

Publication updates the local SQLite FTS5 index immediately. Automatic embedding processes newly published revisions from CLI, SDK, MCP, human review, import and sync only when remote access and a space embedding grant are active. Only missing chunks are sent. Unchanged chunks reuse vectors for the same note and model. Drafts, excluded notes and notes with protected tags stay local. Eligible notes are masked before chunking.

Use `dk stats -space web --vectors` for progress and `dk stats --usage` for usage. Explicit `import --embed` also handles matching existing notes. Revoke space access with `dk authorize -space web --embed --revoke`. Independent grants remain active. See [automatic embedding](docs/remote.en.md#space-grants-and-automatic-embedding).

**Automatic masking (v1.4.0)**. New and edited notes are scanned locally with no setup. Inspect locations with `dk show ID --meta --json`. Local Markdown retains the original. MCP, SDK note reads and `dk context` mask detected values before producing excerpts. Edit masked notes locally. Existing grants still apply. Masking can miss values. [Details and upgrade behavior](docs/remote.en.md#automatic-masking).

For sensitive space names, agents use the `masked-…` alias from `list_spaces`. Local CLI commands still use the original name. Run `make check-privacy` for the [privacy acceptance suite](docs/benchmark.en.md#privacy-acceptance).

**Per-note authorization** is suitable for libraries containing sensitive material.

Use `dk ls` to select two published notes you may share with the provider. Replace `ID_A` and `ID_B` throughout with their IDs. At each interactive prompt, verify the body, destination and model before typing `authorize`. Publishing a note never grants remote access.

```sh
dk ls --default
dk authorize ID_A --default --embed
dk authorize ID_B --default --embed
dk index --embed --json
dk search "SQLite" --default --hybrid --json
```

`index --embed` processes all authorized body chunks in the selected scope and reuses local vectors by model and revision. `--hybrid` permits sending this query to the embedding service. Stop here if you only need hybrid search.

The default check stays local. With remote access enabled and the key set, `dk doctor --remote --json` calls Embedding and Rerank with fixed test strings. Charges may apply. No notes are sent. Success returns `local`, `embedding`, `dimensions` and `rerank`.

```sh
dk doctor --remote --json
dk index -space web --embed --workers 2 --batch-size 8 --rate 4 --retry=2 --json
```

Batch indexing processes only authorized content. Repeat the command to resume. See [options and progress](docs/cli.en.md#dk-index) and [offline benchmarks](docs/evaluation.en.md).

### 3. Optionally rerank results

```sh
dk authorize ID_A --default --rerank
dk authorize ID_B --default --rerank
dk search "SQLite" --default --rerank --limit 5 --json
```

`--rerank` includes hybrid retrieval and permits sending the query and authorized excerpts to the reranker. At least two of the top 20 fused candidates need reranking grants. Check the top-level JSON fields `mode` and `warnings`. A successful rerank returns `reranked`. Fusion alone returns `hybrid`. If vectors are unavailable, search falls back to `keyword`. See [remote search and privacy](docs/remote.en.md) for revocation and troubleshooting.

## Write, revise and recover

| Action | Command |
| --- | --- |
| Create a note in your editor | `dk new "Deployment guide" --default --pin` |
| Import Markdown | `dk add note.md --default --tags git,ci --task DEV-42` |
| Revise a published note | `dk edit ID` |
| Edit a pending or rejected draft | `dk edit ID --draft` |
| Read a note or list notes to verify | `dk show ID` / `dk ls --stale` |
| Archive, list or unarchive | `dk archive ID` / `dk list --archived` / `dk unarchive ID` |
| Update or rebuild the selected index | `dk index` / `dk index --rebuild` |

Set EDITOR to choose an editor. The default is vi. Both new and edit accept `--file PATH` or `--file -`. Each note allows one pending revision. The published version stays readable until approval. Resolve pending changes before archiving. For noninteractive removal and restoration, use archive and unarchive with both `--yes --revision REV`.

**Knowledge management in v1.4.0**  Check `dk issue list -s web`. Conflicting, superseded and stale notes remain searchable, and stay out of cited Markdown. Use `dk supersede OLD NEW` for a replacement or `dk verify ID --review-after YYYY-MM-DD --reason TEXT` to record a review. Run `dk sync` to refresh tracked sources. Preview permanent deletion with `dk delete ID --dry-run`. Only archived documents can be deleted. Run `dk delete ID` in a terminal and type the full ID. External files and backups remain. See the [CLI guide](docs/cli.en.md#dk-archive).

MCP accepts new knowledge through `propose_knowledge` and revisions through `propose_update`. Read-only sessions hide both. Clients upgrading from v1.3.0 must read MCP lists and search hits from `structuredContent.items`.

Use `--commit SHA --files path1,path2` on project notes and `--review-after YYYY-MM-DD` for a UTC review date. Git checks compare committed files only.

**Knowledge validity and version applicability are independent.** Inspect `validity` and `applicability` with `dk show ID --json`. Review dates, source changes, conflicting facts on the same baseline and supersession affect validity. Switching branches only changes the Git comparison. It leaves notes, approvals and review dates intact. The TUI library shows the baseline and checks applicability on opening details.

| Applicability | Meaning |
| --- | --- |
| `general` | No complete project commit and file baseline. Legacy behavior applies. |
| `exact` | HEAD matches a verified baseline commit. |
| `compatible` | The commit differs but every associated file has identical committed content. |
| `changed` | Associated files changed. Check the conclusion before use. |
| `unknown` | Local evidence is unavailable. Inspect `evidence_reason`. |

A release branch may retry three times and a development branch eight times. Rechecking with a different commit, the relevant files and a corrected body creates a separate note. Returning to the release branch restores the original citation. Older clients can keep using `freshness` and `issues` for the combined check. Direct citation requires current, applicable knowledge with no unresolved conflicts.

**Recheck a memory when it matters.** `dk context "payment callback" --json` keeps current citations in `sources`. Relevant older notes can appear separately in `reference_candidates` when review is due, files changed or Git evidence is unavailable. Check the code before using a lead. Use `--current-only` to omit leads. After checking an agent note, submit its full text, evidence and next review date with [propose_update](docs/agents.en.md#rechecking-a-memory). A published revision must pass citation checks again.

MCP asks agents to check directly relevant leads proactively and call `check_task_reviews` before finishing. Clients trigger this check. If evidence is missing, `defer_recheck` records a reason without extending validity. Inspect local records with `dk history ID -s web --rechecks`.

## Data and permissions

If SQLite is damaged, `dk backup DIR` can still copy source files. Restoring a trusted backup to a new directory stops if published notes fail approval checks. Keep the original library and verify the backup before retrying.

- The CLI defaults to `~/.dayknow`. Override it with `--home` or `DAYKNOW_HOME`. Use `dk backup` to include configuration, space mappings, sync sources, notes and permissions. Direct file edits invalidate approvals. Use edit instead. If index.sqlite is lost, rebuild in each project and separately run `dk index --personal --rebuild`.
- Use `-space .` or `-space /path/to/repo` to access earlier Git project knowledge and verify committed files. Linked worktrees share a key derived from the Git common directory. Moving that directory changes the key. A bare name such as `web` is independent of `./web` and has no Git checkout for freshness checks.
- Use `--personal` in the human CLI to include private notes. MCP v1.3.0 excludes personal storage. Reading does not authorize external processing.
- BM25 search matches all terms and supports Chinese single characters and ordered bigrams. Optional vector search and reranking require separate grants. See [remote models and privacy](docs/remote.en.md).

## Development and retrieval benchmarks

For benchmarks alone, clone the repository and enter the `dayKnow` root with Go 1.25+ installed. `benchmark.sh` runs the current working tree via `go run ./scripts/benchmark`. Rerun it after editing the code. Synthetic tests require no prior `dk` installation, build or `dk init`.

### Offline development and regression tests

```sh
go mod download
./scripts/benchmark.sh --k 10
./scripts/benchmark.sh --extended
```

The initial dependency download needs network access. The following commands require no API key and make no remote model calls.

| Command | Purpose |
|---|---|
| `go test ./...` | Run tests across all packages |
| `make check` | Run tests, static analysis and formatting checks |
| `./scripts/evaluate.sh quality` | Check retrieval quality with simulated models |
| `./scripts/evaluate.sh scale` | Measure import, sync, indexing and search with 100, 1,000 and 10,000 notes |
| `./scripts/benchmark.sh` | Measure local keyword retrieval with K set to 10 by default |

The script uses [24 fixed bilingual cases](internal/store/testdata/retrieval.tsv) in a temporary library that it removes on exit. It leaves your existing library untouched. FTS5 / BM25 retrieves 17/24 targets in the top ten (Recall@10 0.7083, MRR@10 0.6667).

`--extended` adds 96 bilingual paraphrases. Local top-ten hits reach 78/120. `--reuse-query` requires `--live`. Modes share successful embeddings for identical queries, endpoints and models in memory until exit. For 120 questions with reranking, expect 245 requests instead of 485, or 242 instead of 482 with cached documents. Timings include cache hits. Disable reuse for latency comparisons.

### Test synthetic cases with Moark

Set `MOARK_API_KEY` through a secret manager in the shell running the script. `--live` sends synthetic texts and queries and may incur charges. Add `--rerank` to test reranking alongside keyword, vector and RRF hybrid retrieval.

```sh
./scripts/benchmark.sh --live --rerank > "$HOME/dayknow-sample.json"
```

Keep synthetic data and compare runs with the commands below. For live evaluation add `--live --rerank` to both runs. Reuse saves document embedding calls. Queries and reranking may still incur charges. See the [measured baseline](docs/baseline.en.md).

```sh
./scripts/benchmark.sh --keep --output benchmark.json
./scripts/benchmark.sh --reuse --compare benchmark.json --check-regression --output benchmark-next.md
```

`--check-regression` exits nonzero if Recall, MRR or Top 1 drops. Add `--max-p95-increase 25` to catch a P95 increase above 25% in any mode. Query reuse cut requests from 482 to 242 in the [v3 run](docs/baseline.en.md).

### Evaluate an existing library

Generate local labels from current published titles and IDs in one space or default storage. The sensitive TSV is created with mode `0600` and never overwrites a file. Rewrite titles into realistic questions and verify expected IDs before benchmarking. Title matches can inflate scores.

```sh
./scripts/benchmark.sh --space dayknow --generate-cases "$HOME/dayknow-cases.tsv"
```

For live tests, publish notes in the selected space, enable the Moark configuration above and index authorized content first. The script reuses cached vectors. It never approves real notes, grants access or generates document vectors.

Alternatively, create `$HOME/dayknow-cases.tsv` in UTF-8 with the tab-separated headers `query` and `ids`. Each row contains a question and the full relevant note IDs, separated by commas if needed. Replace `dayknow` with your space name or replace `--space dayknow` with `--default` for default notes.

```sh
./scripts/benchmark.sh --space dayknow --cases "$HOME/dayknow-cases.tsv"
./scripts/benchmark.sh --space dayknow --cases "$HOME/dayknow-cases.tsv" \
  --live --rerank > "$HOME/dayknow-results.json"
```

The first command tests local keywords only. The second sends questions and authorized candidate snippets, which can include notes outside the labels. Confirm permission to share them first. In the JSON report, check `Degraded` and `Warnings` before comparing `Recall`, `MRR` and `P95ms`. Token counts in `Usage` depend on what the service reports.

## Agents and development

`dk context QUERY --hybrid` permits sending the task query. Use `--rerank` to rank authorized candidate snippets. File hints stay local. Pinned and file matches come first. `sources` records the ID, revision and location of complete citation headings. Budgets cover Markdown only. Check `mode`, `warnings` and `truncated` before citing.

MCP defaults to local retrieval. Only when the user permits sending task queries, start `dk mcp -space web --allow-hybrid` and pass `hybrid: true` to `get_context` or `search_knowledge`. Reranking additionally requires `--allow-rerank` at launch and `rerank: true` per request. Only authorized snippets qualify. The server rejects requests beyond its startup permissions.

### Connect an agent over MCP

**Knowledge hub (v1.3.0)**  If `dk mcp --help` lists `--no-space-management`, trusted clients can use `"args": ["mcp"]`. **Check existing entries before upgrading.** The bare command now searches default storage and all active named spaces, accepts targeted submissions and can create, rename, archive and restore named spaces. Use `--default` to retain the earlier read-only default library, `--no-space-management` for submissions without space management, or `--read-only` for queries across the hub. Personal storage is excluded. The single-space example below also works on v1.2.0. [Migration and permissions](docs/agents.en.md#knowledge-hub)

MCP returns permission-aware `instructions` at initialization. Read-only sessions start with `get_context` and citation checks. Agents use DayKnow as their default long-term knowledge base. In writable sessions, use `owner=agent` for verified, reusable findings the agent saves automatically and `owner=user` when the user explicitly asks to save or remember something. Skip routine progress and speculation. Respect requests not to save. Check `search_knowledge` first, use `propose_knowledge` for new findings and `propose_update` for corrections. Clients decide whether to follow this guidance. Publication may trigger authorized embedding independently of query permissions.

For access to just one project, run `dk init` and create the space with `dk space create dayknow` if missing. Add a local server in any MCP stdio client. Set the command to `dk` and the arguments to `mcp --space dayknow`. The client starts the server on demand. For clients that use `mcpServers`, merge this entry into the existing configuration.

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

This example permits reads and submissions. Replace the `dayknow` argument with your space name. For read-only access, append `"--read-only"` to the arguments. If the client cannot find `dk`, set `command` to the absolute path printed by `command -v dk`. Restart the client and check its tool list for `get_context`. [Other formats and troubleshooting](docs/agents.en.md#mcp-stdio)

Copy the entire [dayknow directory](skills/dayknow) into your agent's skills directory, including [SKILL.md](skills/dayknow/SKILL.md) and its [Chinese translation](skills/dayknow/SKILL.zh.md). Go 1.25+ applications can import `github.com/sanm00/dayKnow`. See the [DevFlow example](examples/devflow/context.go) and [SDK, CLI and MCP contracts](docs/api.en.md). The SDK has no approval API.

[Changelog](CHANGELOG.en.md) · [Roadmap](ROADMAP.en.md) · [Research](docs/research.en.md) · [Product draft](docs/product.en.md) · [Architecture draft](docs/architecture.en.md).

### Agent retrieval preference

`agent.retrieval` defaults to `smart` and also accepts `keyword`, `hybrid` or `rerank`. Configuration alone sends nothing. Use `--use-policy` only with permission to send this task query. Reranking also requires separate snippet grants.

```sh
dk config agent.retrieval smart
dk context "SQLite" -space web --use-policy --json
```

## Community and license

See [Contributing](CONTRIBUTING.en.md) for tests and PR guidance. Use [Issues](https://github.com/sanm00/dayKnow/issues) for bugs and feature requests. Report vulnerabilities [privately](SECURITY.en.md) and follow our [code of conduct](CODE_OF_CONDUCT.en.md).

DayKnow is distributed under the [MIT license](LICENSE). Keep the copyright and license notice in copies or substantial portions. Dependencies retain their own licenses.

### Local retrieval regression

Ordinary keyword search uses titles and Markdown headings to reorder the first 40 candidates and collapses copies differing only in prose blank lines, line endings and trailing spaces. `--explain` shows lexical match locations per result (`matches` in JSON), not model confidence. Use `--exact` for strict matches or select a source with `-space`. Run `go test ./internal/store -run TestManualRetrieval -count=1 -v` to compare top-five hits and mean reciprocal rank for 12 questions against bilingual manuals in a temporary library offline.

### Sync and duplicate reports

Save one plan per destination, then replay it on demand. Changes follow the publication policy. Missing files stay in the library.


```sh
dk import ./docs -space web --sync
dk sync -space web --dry-run
dk sync -space web
dk sync --global --dry-run
dk duplicates --global --json
```

Group published notes with byte-identical bodies across selected spaces. The default is global. This command returns IDs, titles and sources without merging or deleting anything.

### Agent memory

Install the shared Codex or Claude Code skill with `bash skills/install.sh codex /path/to/project` or substitute `claude`. See the [task memory guide](docs/agents.en.md) for project instructions, MCP and citation checks.

### DevFlow task memory

The [SDK adapter](examples/devflow/memory.go) reads published task references across explicit spaces and submits a note to one selected destination. Run `go test ./examples/devflow -run TestTaskMemory -v` for the offline workflow.

### Compare local search modes

The benchmark runs both `keyword` (BM25 baseline) and `guided` (local CLI ranking). Use `--docs` offline for the bilingual manuals. The command uses temporary storage and rejects live calls. With `--compare` and JSON output it also creates a Markdown report. Use fresh filenames. Quality checks cover Recall, MRR and Top1. Add `--max-p95-increase 25` to limit latency regression to 25%. Historical reports without Guided compare shared modes only. Changing manual content changes the baseline.

```sh
./scripts/benchmark.sh --docs --k 5 --output manuals.json
./scripts/benchmark.sh --docs --k 5 --compare manuals.json --check-regression --output manuals-next.json
```

Run `./scripts/benchmark.sh --synthetic --size 100` to evaluate 312 labeled queries and 24 no-answer queries in a temporary library. The suite also supports 1,000 and 10,000 documents. See the [benchmark guide](docs/benchmark.en.md#synthetic) and [comparison](reports/README.md).

## Smart search

`--smart` tries local search first. When local evidence is weak or the query asks for a comparison, it can send the original query for embedding if `remote.enabled` is true and authorized vectors are available. Reranking requires separate grants for at least two excerpts and is skipped when the leaders agree. Searches that include personal notes, quoted literals and detected sensitive queries stay local. Use `--keyword` to force a local search.

```sh
dk search "SQLite" -space web --smart --explain
dk config search.mode smart
dk search "SQLite" -space web --explain
dk search "SQLite" -space web --keyword
```

Use `--tags sensitive` to keep a note out of remote embedding and reranking, even with a grant. Local searches still find it. Queries with detected sensitive values stay local. Remote requests for authorized notes use masked content. Detection can miss sensitive material. Use `--keyword` for a confidential query.

With `--explain`, a requested mode of `smart` and an actual mode of `keyword` mean Smart chose local retrieval. Check `meta.decision.reason` in JSON. `protected_tag` indicates a protected tag filter, `sensitive` a sensitive query, and `remote_disabled` a disabled remote service.

For local Smart questions, a result marked `example_for` shows how to call an API mentioned in the first answer. It comes from another section of the same note and revision. At most one example appears after the other results if there is room within the limit. Quiet output and context citations list the note once.

`--use-policy` remains available for compatibility. Agent and MCP permissions are unchanged. `meta.decision` includes the routing reason, lexical score, request counts, cache hit and elapsed time. The score is a heuristic. Run `./scripts/benchmark.sh --routing --output smart.json` with a new filename for the [offline evaluation](reports/README.md).

## Automatic reranking and query cache

`--auto` permits sending the query for embedding when authorized document vectors exist. It skips reranking when lexical and vector leaders agree or fewer than two candidates have rerank grants. Otherwise the query and granted excerpts may leave the device. Check `mode` and `warnings` for fallback. `dk search` follows `search.mode`.

`--cache` is opt-in with vector, hybrid, rerank, auto or smart searches. It stores a query digest and vector in index.sqlite, isolated by endpoint, model, dimensions and selected spaces. Treat vectors and hashes as sensitive. Entries expire after 24 hours and are pruned on cache use, with a 1,024-entry library limit. Grants are checked on each search. Benchmark query reuse is independent.

```sh
dk search "SQLite" -space web --auto --cache --explain
dk stats --cache
dk stats --usage --embed-price 1 --rerank-price 2
dk cache clear
```

`dk stats --cache` shows active entries and lifetime hit rate since clear. `dk cache clear` removes all query vectors and hit counters across this library, leaving document vectors intact. `--usage` shows mean endpoint latency since timing was introduced. Prices are examples per million tokens in the same currency. Estimates use only positive reported totals across all models at each endpoint type. Null means unpriced or unknown. Verify actual fees with the service.

### Agent acceptance checks

After `make build` run `python3 scripts/agent-check.py` for a disposable cross-session MCP test. Add `--clients codex claude` for installed client connection checks. See [troubleshooting](docs/agents.en.md#agent-acceptance-checks).

### Document retrieval acceptance

Local search uses Markdown headings and body text to select excerpts. Weak fallback matches may return no results. Use `dk search QUERY --exact` to inspect strict matches.

Run `./scripts/benchmark.sh --documents accept --mode smart` from the repository root. Choose `dev`, `accept` or `verify` for 66, 100 or 50 queries. Omit `--mode` for Guided. Both modes use the same 28 Markdown files offline. Add `--output results.json` for per-query details. Failed thresholds return a nonzero exit status. See the [acceptance report](reports/README.md).
