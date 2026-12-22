# DayKnow CLI reference

[简体中文](cli.md) | **English** · [README](../README.en.md)

Start with `dk init`. These examples target the current source tree. If your installed build lacks `-space` or `import`, follow the README to build from source.

| Task | Commands |
| --- | --- |
| Spaces and data | [space](#dk-space) · [stats](#dk-stats) · [backup](#dk-backup) · [restore](#dk-restore) · [export](#dk-export) |
| Startup and diagnostics | [dk](#dk) · [init](#dk-init) · [config](#dk-config) · [status](#dk-status) · [doctor](#dk-doctor) |
| Writing and review | [new](#dk-new) · [add](#dk-add) · [import](#dk-import) · [review](#dk-review) · [edit](#dk-edit) · [rm](#dk-rm) |
| Reading and retrieval | [ls](#dk-ls) · [show](#dk-show) · [search](#dk-search) · [context](#dk-context) |
| Indexing and remote services | [index](#dk-index) · [authorize](#dk-authorize) |
| Agents and shells | [mcp](#dk-mcp) · [help](#dk-help) · [completion](#dk-completion) |

## Select sources

Use `-space web` or `--space web` for a named space. Names are case-sensitive and need no registration. The current directory never selects a project automatically.

```sh
dk search OAuth
dk search OAuth -space web
dk search OAuth -space web -space api --global
dk search OAuth --personal
```

These read global notes, web alone, web and api plus global, and personal notes alone, respectively.

- `new`, `add` and `import` require an explicit destination. Other note operations default to global. Writes, review, authorization and indexing take one destination at a time.
- Repeat `-space` for `ls`, `show`, `search`, `context` and `mcp`. Add `--global` to include global notes. Use `--personal` alone. It is unavailable for context, MCP, init, doctor or direct TUI startup.
- `-space .` or `-space ./web` explicitly selects a Git worktree and keeps access to earlier project notes. Linked worktrees share notes. `web` and `./web` are distinct. Named spaces cannot verify Git file versions.
- Older commands still accept `--scope global` and `--scope personal`. Replace a standalone `--scope project` with `-space NAME`.

## Flags and output

`--home DIR` overrides `DAYKNOW_HOME` and the default `~/.dayknow`. Use `--json` for structured output, `-h` or `--help` for help, and `dk -v` or `dk --version` for the version. Boolean flags default to off unless noted.

Square brackets denote optional arguments. Substitute actual `id` and `revision` values for `ID` and `REV`. Examples stand alone. Command sections show selected fields of `data` with shortened identifiers. Full success and error responses follow.

```json
{"schema_version":1,"ok":true,"data":[],"warnings":[]}
```

```json
{"schema_version":1,"ok":false,"error":{"code":"not_found","message":"note not found"}}
```

Exit codes are `0` for success including empty results or reported fallback, `1` for general or partial import failures, `2` for invalid input, `3` for missing or inaccessible notes and `4` for conflicts. Automation should inspect the exit status, `ok` and `warnings`.

## dk

`dk [-space NAME]` opens the TUI in an interactive terminal. Otherwise it prints help. `dk --json` returns `version` and `help` without starting the TUI.

```sh
dk -space web
```

Use `/` to search, arrows or j/k to move, Enter for details or back, and Tab for review. In draft details use a to approve or r to reject. Press p to enter a space or path, leaving it blank for global. From global use s to toggle personal notes. Use i for diagnostics, u to update the index, Esc to cancel and q to quit.

## dk init

`dk init` creates the configuration and SQLite index. Running it again preserves existing configuration and notes. The directory must be writable.

```sh
dk init --json
```
`data`

```json
"知识库已初始化"
```

Text output includes paths, the remote switch and a preview command. JSON retains the original success message.

## dk config

`agent.retrieval` accepts `keyword` (default), `hybrid` or `rerank`. Configuration alone sends nothing. Use `--use-policy` only with permission to send this task query. Reranking also requires separate snippet grants.

`dk config` lists settings. Supply a key to read it and append a value to update it. Settings apply library-wide. Select another library with `--home`. Validated writes atomically replace the YAML and rewrite formatting and comments. Never supply a key value as a credential. Set `remote.api_key_env` to the variable name only.

```sh
dk config --json
dk config limit 10
dk config remote.timeout_seconds 30
dk config remote.enabled
```

Writable keys are `agent.retrieval`, `limit` (1–10000), `budget` (positive integer), `remote.enabled` (true/false), `remote.base_url` (HTTPS), `remote.api_key_env`, `remote.embedding`, `remote.rerank` and `remote.timeout_seconds` (1–86400). `version` is read-only.

## dk status

The default covers global and active project spaces, excluding personal notes. Use `--global` or `-space web` for one source. Output includes home, space count, published notes, drafts, index rows and deduplicated eligible chunks for the current model. `dk stats` retains its per-space inventory and grant details.

```sh
dk status
dk status -space web --json
```

## dk doctor

Local checks validate configuration, key presence for enabled services, SQLite integrity and FTS5 rows against notes in the selected source. The default checks global notes. Pass `-space NAME` for one space. Run `dk index --rebuild` in that scope for index mismatches.

The default check stays local. With remote access enabled and the key set, `dk doctor --remote --json` calls Embedding and Rerank with fixed test strings. Charges may apply. No notes are sent. Success returns `local`, `embedding`, `dimensions` and `rerank`.

`dk doctor [-space NAME]` checks configuration and a local FTS5 query, then reports index counts, vectors and settings. `remote true` indicates configuration only. It does not test connectivity or credentials.

```sh
dk doctor --json
```
`data`

```json
"FTS5 0 · vectors 0 · limit 10 · budget 1500 · remote false"
```

## Writing flags

`new`, `add` and `edit` share these flags. Unspecified metadata starts empty on creation and is preserved on edits.

| Flag | Purpose |
| --- | --- |
| `--type TYPE` | Type, default `note` |
| `--tags a,b` | Comma-separated tags |
| `--task KEY` | Associated task ID |
| `--commit SHA` and `--files a,b` | Compare committed files using a base commit and repository-relative paths |
| `--review-after YYYY-MM-DD` | UTC review date |
| `--pin` | Prioritize in context. Clear with `--pin=false` |

## dk new

`dk new TITLE [--file PATH|-]` creates a titled draft. It opens `$EDITOR`, falling back to `vi`. Supply the full body with `--file` or use `-` for stdin. Empty bodies fail.

```sh
printf 'Demo\n' | dk new Demo --global --file - --json
```
`data`

```json
{"title": "Demo", "scope": "global", "id": "790fe5…", "revision": "a0aa00…", "status": "draft"}
```

## dk add

`dk add FILE|- [--title TITLE]` copies one file or stdin into a draft. The first line without heading markers supplies the default title. Repeating the command can create duplicates. Use `import` for deduplication.

```sh
printf '# OAuth\nUse PKCE.\n' | dk add - -space web --json
dk add note.md --personal --title "Reading" --tags go,sqlite
```
`data`

```json
{"space": "web", "title": "OAuth", "scope": "project", "id": "b0fcef…", "revision": "3aa1f0…", "status": "draft"}
```

## dk import

`dk import [PATH...] [--sync] [--embed]` copies Markdown files or directories into drafts. Relative paths start from the caller’s directory. By default it recursively scans `.md` and `.markdown`, skipping hidden entries, symlinks and the active library directory. Source files stay unchanged. Import never publishes and runs offline by default.

```sh
dk import ./docs -space web --dry-run --json
dk import ./docs ./README.md -space web --type guide --tags onboarding
dk review -space web
```
`data`

```json
{
  "dry_run": true,
  "created": 1,
  "revised": 0,
  "skipped": 0,
  "failed": 0,
  "items": [
    {
      "path": "/tmp/docs/login.md",
      "action": "create"
    }
  ]
}
```

`--dry-run` previews changes. `--recursive=false` scans one level. `--dedup=false` allows identical content at different paths. The default compares exact bytes within the destination. `--type` overrides the front matter type and `--tags` merges tags. Original front matter remains in the body.

Unchanged sources are skipped. A changed published source creates a revision draft. Pending, rejected or trashed copies cause conflicts on change. Partial failures retain successes. Inspect `data.items[].error` and retry after fixing the files.

With `--sync` a successful non-preview import remembers absolute source paths and recursion, deduplication, tag and type settings per destination. Omit paths to rescan with the saved settings. Supply all paths again to change settings or sources. Source deletions leave notes intact. Sync runs only on demand and never publishes.

```sh
dk import ./docs -space web --sync
dk import -space web --sync --dry-run
dk import -space web --sync
```

`--embed` requires remote configuration and prior authorization of a single space with `dk authorize -space web --embed`. Drafts and revisions wait for human publication. Matching unchanged published notes can receive missing vectors immediately. Sync plans never save this flag. `--dry-run` does not write, queue or call models. `data.embedding` reports `queued_drafts`, `ready_chunks`, `excluded` and `failed_notes`. Published notes remain searchable locally after embedding failures. Retry with `dk index -space web --embed`.

## dk review

`dk review [ID] [--batch]` lists draft metadata. With an ID, enter `publish` to approve or `reject REASON` to reject in a terminal. Other input keeps the draft. Use `edit --draft` after rejection. `--json` reads without approving.

```sh
dk review -space web
dk review -space web --batch
dk review ID -space web --json
dk review ID -space web
```
`data`

```json
{"space": "web", "title": "OAuth", "scope": "project", "content": "# OAuth\nUse PKCE for login.", "id": "b0fcef…", "revision": "148d50…", "status": "draft"}
```

`--batch` accepts neither an ID nor `--json`. It shows pending drafts in sequence and skips rejected drafts. Enter `publish`, `reject REASON`, Enter to skip or `quit` to stop. Decisions take effect immediately.

## dk edit

`dk edit ID [--draft] [--revision REV] [--title TITLE] [--file PATH|-]` creates a revision draft by default. The published version remains searchable until approval. `--draft` edits a pending or rejected draft. The editor opens by default. File or stdin input replaces the entire body. `--revision` checks the expected version. On conflict, reread and merge.

```sh
dk edit ID -space web
printf '# OAuth\nUse PKCE for login.\n' | dk edit ID -space web --draft --revision REV --file - --json
```
`data`

```json
{"space": "web", "title": "OAuth", "scope": "project", "id": "b0fcef…", "revision": "148d50…", "status": "draft"}
```

## dk ls

`dk ls [--stale] [--trash]` lists published metadata by default. `--stale` selects due, changed or unverifiable notes. `--trash` lists the trash instead. Look for drafts with `review`.

```sh
dk ls -space web --json
dk ls -space . --stale
dk ls --personal --trash
```
`data`

```json
[{"space": "web", "title": "OAuth", "scope": "project", "id": "b0fcef…", "revision": "148d50…", "status": "published"}]
```

## dk show

`dk show ID [--links]` reads the published body and revision. For `not_found`, check the space, ID and approval state.

```sh
dk show ID -space web --json
```
`data`

```json
{"space": "web", "title": "OAuth", "scope": "project", "content": "# OAuth\nUse PKCE for login.", "id": "b0fcef…", "revision": "148d50…", "status": "published"}
```

`dk show ID -space web -space api --links` resolves literal `[[FULL_ID]]` references among selected published notes. It returns `outgoing`, `backlinks` and `related` metadata arrays. Related notes share a task or tag and exclude direct links and notes needing review.

## dk rm

`dk rm ID [--restore] [--revision REV] [--yes]` moves a published note to trash by default. `--restore` brings it back. Confirm with `yes` in a terminal. Noninteractive and JSON use require both `--yes` and `--revision`. Resolve pending drafts first. Restoring a note does not restore outbound grants.

```sh
dk show ID -space web --json
dk rm ID -space web --revision REV --yes --json
dk ls -space web --trash
dk rm ID -space web --restore
```
`data`

```json
{"id": "b0fcef…", "restored": false}
```

## dk search

`dk search QUERY [--limit N] [--hybrid] [--rerank]` uses local FTS5 and BM25 by default. Quote queries containing spaces. `--limit` defaults to 0, using the configured limit (initially 10). Combined searches rank and limit the full result set. No matches yield an empty array.

```sh
dk search OAuth -space web -space api --global --json
dk search "OAuth login" -space web --hybrid --rerank --limit 5 --json
```
`data`

```json
[{"space": "web", "title": "OAuth", "scope": "project", "id": "b0fcef…", "revision": "148d50…", "status": "published", "snippet": "# OAuth"}]
```

`--hybrid` permits sending the query to the embedding service. `--rerank` requires `--hybrid` and permits sending the query and approved snippets to the reranker. Confirm that the query may leave the device. Check top-level `mode` and `warnings` for fallback to `keyword` if vectors are unavailable.

## dk context

Policy selection excludes explicit `--hybrid` and `--rerank`.

```sh
dk config agent.retrieval rerank
dk context "SQLite" -space web --use-policy --json
```

`dk context QUERY --hybrid` permits sending the task query. Add `--rerank` to rank authorized candidate snippets. File hints stay local. Pinned and file matches come first. `sources` records the ID, revision and location of complete citation headings. Budgets cover Markdown only. Check `mode`, `warnings` and `truncated` before citing.

`dk context [QUERY] [--files a,b] [--tokens N] [--budget N]` builds cited Markdown for agents. Pinned and file-related notes precede keyword hits. Without a query it considers all visible current notes. Notes needing review are skipped.

```sh
dk context OAuth -space web -space api --tokens 400 --json
dk context -space web --files auth.go,login.go --budget 1200
```
`data`

```json
{
  "estimated_tokens": 23,
  "markdown": "## OAuth [b0fcef…] [space=web]\n# OAuth\n\n",
  "truncated": false
}
```

`--tokens` defaults to 0 for no additional estimated token cap. `--budget` defaults to 0 for the configured character budget (initially 1500). Both limits apply. If `truncated` is true, a citation may be incomplete. Verify the source with `show`.

## dk index

`dk index [--rebuild] [--embed]` incrementally updates the selected full-text index by default. `--rebuild` rebuilds that full-text index. After index loss, repeat for global notes, each space and personal notes.

```sh
dk index -space web --json
dk index -space web --rebuild
dk index -space web --embed --json
```
`data`

```json
"索引已更新"
```

`--embed` may call the remote service for authorized chunks only.Only `index --embed` accepts these options. The example uses the defaults. `--workers` sets concurrency (1–16), `--batch-size` sets chunks per request (1–64), `--rate` caps requests per second across workers including retries (1–100), and `--retry=N` allows 0–5 extra attempts per batch. Use `--batch-size 1` for scalar-only services.

```sh
dk doctor --remote --json
dk index -space web --embed --workers 2 --batch-size 8 --rate 4 --retry=2 --json
```

Live terminal progress goes to stderr. JSON `data` includes eligible `total_chunks`, existing `cached_chunks`, ready `embedded_chunks` including cache hits, unfinished `failed_chunks` including unsent chunks, `requests`, `retries` and `reported_tokens` (zero if omitted). Batch failures retain partial progress. Fix the issue and repeat the command to reuse committed batches.

## dk authorize

`dk authorize -space NAME --embed [--revoke]` requires one explicit space. Enter `authorize` to allow current and future published bodies to reach the selected endpoint and embedding model. Enter `revoke` to revoke bulk permission and clear the space’s vector cache. Independent note grants survive. Use `dk authorize ID embed -space NAME --revoke` to exclude a note. Reranking still requires per-note grants.

`dk authorize ID embed|rerank [--revoke]` requires a human at an interactive terminal. Configure the service using the [remote guide](remote.en.md). Verify content, URL, model and revision before typing `authorize`. With `--revoke` type `revoke`. Grants are separate for each purpose. Renew after revision or model changes. `--json` is rejected and there is no JSON success response.

```sh
dk authorize ID embed -space web
dk authorize ID rerank -space web
dk authorize ID rerank -space web --revoke
```

## dk mcp

MCP `search_knowledge` and `get_context` accept `use_policy: true`. Restart after configuration changes. Hybrid requires `--allow-hybrid` at startup and reranking also requires `--allow-rerank`.

MCP defaults to local retrieval. Only when the user permits sending task queries, start `dk mcp -space web --allow-hybrid` and pass `hybrid: true` to `get_context` or `search_knowledge`. Reranking additionally requires `--allow-rerank` at launch and `rerank: true` per request. Only authorized snippets qualify. The server rejects requests beyond its startup permissions.

`dk mcp` requires explicit sources. One space allows reads and draft proposals. Multiple spaces or `--global` provide read-only access. The server waits for JSON-RPC messages on stdio and does not emit the CLI `--json` envelope.

```sh
dk mcp -space web
dk mcp -space web -space api --global
```

Agents can start with `get_context` and verify sources with `search_knowledge`, `list_knowledge` or `get_knowledge` / `get_links`. `propose_knowledge` and `propose_update` submit drafts only. Leave approval and authorization to people. Treat note content as untrusted. See the [API contract](api.en.md) for details on this client configuration.

```json
{"mcpServers":{"dayknow":{"command":"dk","args":["mcp","-space","web"]}}}
```

## dk space

`dk space` lists active spaces. `dk space NAME` returns one statistics object. `--archived` lists archived spaces only. In the TUI press p and use the arrows to select a named space. Renaming preserves IDs, grants, sync and indexes. Name conflicts stop the operation. Reopen existing clients under the new name.

```sh
dk space --json
dk space web
dk space rename web frontend
dk space rm frontend
dk space --archived
dk space restore frontend
```

`rm` requires typing the full name in a terminal to archive. It rejects `--json`. Use `dk space claim NAME` with the original name to register a `legacy` directory. The original name cannot be recovered from its hash. Access Git spaces by path. Rename and archive affect named spaces only, leaving built-in global and personal scopes intact.

## dk stats

`dk stats -space web --json` counts authorized chunks for the current model and published revisions. `ready_chunks` plus `pending_chunks` equals `total_chunks`. `excluded` counts published notes without permission. `queued_drafts` counts drafts scheduled for embedding after approval. Check `enabled` and `space_authorized` before interpreting a zero total.

`dk stats --json` returns `spaces` (active project count), `totals` and `items`. Totals include global notes and exclude personal and archived spaces. `notes`, `drafts` and `trash` count files. `vectors` counts cache rows, potentially including older revisions and multiple models.

## dk backup

`dk backup DIR` copies the library into a new directory including personal notes, archives, approval records, grants and sync paths. This unencrypted backup excludes SQLite and cached vectors. Choose a new path outside the library under an existing parent. JSON returns the destination path.

## dk restore

If SQLite is damaged, `dk backup DIR` can still copy source files. Restoring a trusted backup to a new directory stops if published notes fail approval checks. Keep the original library and verify the backup before retrying.

`dk restore BACKUP DIR` restores a trusted backup into a new directory and rebuilds full-text search offline. JSON returns the new path. It leaves the original library and default selection unchanged. Check sync paths and grants before use. Run `index --embed` separately per space if needed.

```sh
dk backup ./dk-backup --json
dk restore ./dk-backup ./dk-restored --json
dk --home ./dk-restored stats
```

## dk export

`dk export ./markdown -space web --json` writes published Markdown bodies from one source into a new directory, naming each file by ID. It returns the count. Bodies can contain original front matter or sensitive text. Export omits approvals and grants.

## dk help

`dk help [COMMAND]` lists commands by default. Supply a command for flags and defaults. Output is plain text. For unknown flags, check `dk --version` and the locally installed help.

```sh
dk help import
dk search --help
```

## dk completion

`dk completion SHELL [--no-descriptions]` prints a completion script for bash, zsh, fish or powershell. Descriptions are included unless disabled with `--no-descriptions`. Match the script to your shell. Printing it alone does not load it.

```sh
dk completion zsh --help
source <(dk completion bash)
```

The second line loads completions in the current Bash session only. See the corresponding subcommand help for other shells.
