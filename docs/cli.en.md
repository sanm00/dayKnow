# DayKnow CLI reference · new specification

[简体中文](cli.md) · [README](../README.en.md)

This version includes breaking changes. Audit scripts before upgrading. Replace the old `--global` with `--default` and remove `--scope`. Existing global storage remains the default library.

[dk](#dk) · [dk init](#dk-init) · [dk config](#dk-config) · [dk auth](#dk-auth) · [dk status](#dk-status) · [dk doctor](#dk-doctor) · [dk space](#dk-space) · [dk stats](#dk-stats) · [dk cache](#dk-cache) · [dk new](#dk-new) · [dk add](#dk-add) · [dk import](#dk-import) · [dk sync](#dk-sync) · [dk duplicates](#dk-duplicates) · [dk review](#dk-review) · [dk edit](#dk-edit) · [dk archive](#dk-archive) · [dk delete](#dk-delete) · [dk issue list](#dk-issue-list) · [dk supersede](#dk-supersede) · [dk verify](#dk-verify) · [dk ls](#dk-ls) · [dk show](#dk-show) · [dk search](#dk-search) · [dk context](#dk-context) · [dk index](#dk-index) · [dk authorize](#dk-authorize) · [dk export](#dk-export) · [dk backup](#dk-backup) · [dk restore](#dk-restore) · [dk mcp](#dk-mcp) · [dk help](#dk-help) · [dk completion](#dk-completion)

## Selecting spaces

| Search | Included spaces |
|---|---|
| `dk search SQLite` | Default and all active named spaces, excluding personal |
| `dk search SQLite --global` | Default and active named spaces, excluding archives, unclaimed folders and path-only Git spaces |
| `dk search SQLite --default` | Default only |
| `dk search SQLite --personal` | Personal only |
| `dk search SQLite -space web` | Only web |
| `dk search SQLite -space web -space api` | web and api |
| `dk search SQLite --default -space web` | Default and web |
| `dk search SQLite --default --personal` | Default and personal |
| `dk search SQLite --global --personal` | Global plus personal |

Browse across spaces and write to one destination. Bindings select a destination for new notes and identify the checkout for local Git checks. Search scope stays the same. Repeat `-space` or `--space` with case-sensitive names or explicit Git paths.

```sh
dk ls
dk search "DayKnow" --default
dk search "SQLite" -space web -space api
dk search "SQLite" --default -space web --personal
dk search "SQLite" --global --personal
```

`--default` selects default storage and `--personal` selects private notes. `--global` includes default and registered active named spaces, excluding archives, unclaimed folders and path-only Git spaces. Combine it only with `--personal`. Any explicit selector replaces the implicit scope. Writes reject global and multiple destinations.

Global by default for `dk`, `ls` (alias `list`), `context`, `search`, `show`, `review`, `stats` and `status`. `edit`, `archive`, `unarchive`, `delete`, `verify`, `supersede` locate the owner by unique ID. `import`, `index`, `doctor` and `export` start in default storage. Version 1.3.0 starts `mcp` in hub mode. Private notes require opt-in except for full backups.

## Common flags and output

`--home DIR` overrides `DAYKNOW_HOME` and the default path `~/.dayknow`. When trying a policy in an isolated library, select the same library on each call.

### Short ID conflicts and terminal output

Use `-h/--help` and `-v/--version` for help and version. `--json` keeps full IDs for automation. For a short ID conflict, use `dk ls --json` to get the full ID. Unique hexadecimal prefixes of 8 to 32 characters work in the terminal. Extend ambiguous IDs. Use `--quiet` for compact lists, search results and hidden index progress. `--verbose` prints command and scope to stderr and explains searches. Choose one. `--no-color` and `NO_COLOR` disable styling.

### JSON error fields and exit codes

Scripts should check `ok` first. On a successful submission read `data.action` and `data.status`. Check `dk stats --vectors --json` separately for vector progress. A failed chunk leaves the publication intact.

JSON envelopes contain `schema_version`, `ok`, `data` and `warnings`. Check `error.code` and `error.message` on failure. Exit codes are 0 success including empty or degraded results, 1 runtime or partial failure, 2 invalid arguments, 3 missing or invisible, 4 conflict. MCP uses stdio.

## dk

`dk [SPACE...]`

In a terminal, `dk` opens the TUI. Non-interactive runs print help. The TUI shows results and preview side by side from 80 columns up and stacks results and preview on narrow terminals. Enter opens full-screen reading. Switching spaces, owners or sections returns focus to the list. Arrow keys pressed during loading apply in order when the new list is ready. The preview follows the selection. The initial view matches `dk ls`, including unassigned records. Review includes all owners in the selected scope.

| Task | Keys and behavior |
| --- | --- |
| Search and read | `/` searches locally. Paste text, edit with left/right or clear with Ctrl+U. Use arrows or j/k in the list, Enter to read, PgUp/PgDn to scroll and Home/End to jump. Esc cancels input, leaves details or clears a committed query. Drafts and archives use substring matches in titles and bodies. |
| Scope | `p` filters spaces by name. Use ↑↓ to preview matching titles in each space and Enter to switch, or enter a Git path. Queries survive scope changes. Use `g` for global, `d` for default, `s` for personal and `o` for user, agent or all owners. |
| Write | `n` suggests the project binding. Choose explicitly when unbound. On confirmation `o` changes the new owner from user to agent or back. Enter opens `$EDITOR` or vi. The first line supplies the title. Saving and exiting submits under the review policy. Blank or unchanged text cancels. `e` edits the body in place with its original owner. `h` lists revisions. Publication may trigger authorized embedding. |
| Review | Tab opens drafts. Enter shows the reason, revision diff and embedding notice. Use `v` to toggle the full revision. In details press `a` and type `publish` to approve or `r` and give a rejection reason. Edit rejected drafts with `e` to resubmit. |
| Archive | Press `a` on published notes and enter `yes` to archive. Use `A` to browse archives, then `r` and `yes` to restore. Select an archived note, press `Enter` for details, then uppercase `D` to review the impact. Type `yes` and press `Enter` to delete permanently, or press `Esc` to cancel. Deletion cannot be undone. |
| Tools | Use `?` for help, `:` for commands, Ctrl+R to reload, `t` for library usage, `i` for diagnostics, `u` to refresh selected indexes and `q` to quit. |

The TUI checks local file and directory timestamps about once a second. Changes from another CLI or MCP session refresh the list, preview and pending count. Search and selection are preserved while the note still matches. Updates wait until you finish editing or close a confirmation dialog. Ctrl+R forces a reload.

`SPACE` means one physical target. `SPACE...` denotes a combined read selection.

## dk init

`dk init [--home DIR]`

Initialize YAML, Markdown folders and SQLite without overwriting existing content.

## dk config

`dk config [KEY [VALUE]]`

List, read or set configuration. Store only key variable names.

```sh
dk config limit 10
dk config budget 1500
dk config review.mode smart
dk config index.embedding.mode smart
dk config search.mode smart
dk config search.smart.auto_rerank true
dk config agent.retrieval smart
dk config agent.tokens 2000
dk config display.color auto
```

Optional remote settings. Check the endpoint before enabling remote calls.

```sh
dk config remote.base_url https://api.moark.com/v1
dk config remote.api_key_env MOARK_API_KEY
dk config remote.embedding Qwen3-Embedding-4B
dk config remote.rerank Qwen3-Reranker-4B
dk config remote.timeout_seconds 30
dk config remote.enabled true
```

These settings come from the [recommended example](../examples/config.yaml). Review, search and Agent retrieval default to `smart`. Explicit settings take priority. `display.language` selects zh or en for search summaries. Other prompts remain in Chinese. Color accepts auto or never. `search.mode` sets the default for `dk search` and accepts keyword, vector, hybrid, rerank, auto or smart. `dk search --use-policy` remains compatible. Explicit modes and `--exact` take priority.

```yaml
index:
  embedding:
    mode: smart
    async: true
    retry: 3
review:
  mode: smart
search:
  mode: smart
  smart:
    confidence_threshold: 0.85
    minimum_similarity: 0.4
    auto_rerank: true
  typo: true
  highlight: true
  snippet_length: 240
  rerank_candidates: 20
display:
  language: zh
  color: auto
  short_id: true
  markdown: true
agent:
  retrieval: smart
  tokens: 2000
```

## dk auth

`dk auth login [--stdin]`, `dk auth status` and `dk auth logout` support `--home DIR` and `--json`. Credentials are per library. Use the same `DAYKNOW_HOME` or `--home` as the target process and omit space flags.

1. Check `dk config remote.base_url` and `dk config remote.api_key_env`. Run `dk auth login` and enter the key at the hidden prompt. Each login replaces the one saved credential. For automation, use `--stdin` to pipe one line from a secret manager, up to 8192 visible ASCII bytes without spaces. Keep keys out of arguments and shell history.
2. Run `dk auth status --json` or press `i` in the TUI to see the source and file status. A nonempty environment variable wins. The `source` is `environment`, `file` or `none`. File credentials require the original HTTPS URL including the path (trailing slashes ignored) and variable name. Review environment overrides separately when changing destinations.
3. The `file_status` is `ready` for a match, `missing` for an absent file or `mismatch` for changed settings. For `unsafe` or `invalid`, check ownership, permissions, links and format. DayKnow refuses to use, overwrite or delete unsafe or malformed files. Local search remains available without credentials.
4. `dk auth logout` removes the file only. Environment variables and provider credentials remain active. File rotation takes effect on subsequent remote requests. Restart long-running processes after clearing inherited overrides or changing endpoint configuration.

`auth.json` contains plaintext. The library directory must belong to the current user and deny writes by group and others. The file must be a regular file owned by that user with mode `0600` and no symbolic or additional hard links. DayKnow omits credentials from backup, restore, export and sync. Exclude them separately from manual copies and external backups. MCP exposes no credential management tools. Login and status run offline and leave outbound grants unchanged.

## dk status

`dk status [--project] [--json]`

Inspect notes, drafts, index and vector readiness. Enabled is a configuration state.

## dk doctor

`dk doctor [SPACE] [--remote]`

Check settings, key presence, SQLite and FTS locally. Only `--remote` sends fixed probe text and may incur charges.

## dk space

`dk space [NAME | create NAME | rename OLD NEW | archive NAME | unarchive NAME | claim NAME | bind NAME | unbind | migrate common] [--archived]`

List active spaces or inspect private storage with `--personal`. Bulk imports can register a name. Archive with archive, recover with unarchive or claim an unmapped folder by original name.

From the project directory use `dk space bind NAME` for an existing project, `dk status --project --json` to verify it and `dk space unbind` to remove the mapping. Git worktrees share a binding. Nested repositories resolve independently. Outside Git, bind a directory. Bindings stay on this machine and are omitted from backups. To retire an empty legacy space, run `dk space migrate common --dry-run` then `dk space migrate common`. This removes the empty registration permanently. Data, grants, sync plans and unresolved index rows block removal.

For cross-directory Git checks, run `dk space repo remember` in an already bound checkout. The path stays local and out of backups and MCP responses. Use `dk space repo forget` there to remove it without changing the binding. The current bound checkout takes priority. Elsewhere, DayKnow verifies the recorded root and Git identity against the binding. Missing or ambiguous locations leave validity unknown. A changed file calls for review of the affected conclusion.

`new` (alias `create`) and `add` accept `--owner user|agent` and use the binding unless given an explicit destination. Choose `-s default` or `--default` for shared notes. Missing bindings require selection, or return `space_required` without an interactive terminal. `ls` and `search` default to user and unassigned notes, `context` to all. Filter with `--owner user|agent|all`. Revisions retain ownership. `--agent` marks the submission channel only.

## dk stats

`dk stats [SPACE...] [--tags | --types | --vectors]`

`--tags` and `--types` count published notes. `--vectors` summarizes authorized chunks. Run `dk stats --usage` without space flags for library-wide request counts, responses with valid counts and reported tokens per endpoint. Personal requests and remote probes count too. Only totals are stored. Zero and unknown are distinct. JSON `token_status` distinguishes `no_requests`, `unknown`, `reported_zero` and `reported`. A valid total takes precedence over input or prompt counts, even if zero. Zero does not imply free service. Counters start with this version in index.sqlite and reset when deleting the file or restoring a backup. They are approximate, not billing records.

## Writing flags

new, add and edit support `--type TYPE`, `--tags a,b`, `--task ID`, `--commit HASH`, `--files a,b`, `--pin` and `--review-after YYYY-MM-DD`. Writes follow the publication policy. CLI automation should pass `--agent` to identify its origin. This option excludes private notes and `--draft`. MCP and SDK proposals carry this origin automatically.

## dk cache

`dk cache clear`

`--auto` permits sending the query for embedding when authorized document vectors exist. It skips reranking when lexical and vector leaders agree or fewer than two candidates have rerank grants. Otherwise the query and granted excerpts may leave the device. Check `mode` and `warnings` for fallback. `dk search` follows `search.mode`.

`--cache` is opt-in with vector, hybrid, rerank, auto or smart searches. It stores a query digest and vector in index.sqlite, isolated by endpoint, model, dimensions and selected spaces. Treat vectors and hashes as sensitive. Entries expire after 24 hours and are pruned on cache use, with a 1,024-entry library limit. Grants are checked on each search. Benchmark query reuse is independent.

```sh
dk search "SQLite" -space web --auto --cache --explain
dk stats --cache
dk stats --usage --embed-price 1 --rerank-price 2
dk cache clear
```

`dk stats --cache` shows active entries and lifetime hit rate since clear. `dk cache clear` removes all query vectors and hit counters across this library, leaving document vectors intact. `--usage` shows mean endpoint latency since timing was introduced. Prices are examples per million tokens in the same currency. Estimates use only positive reported totals across all models at each endpoint type. Null means unpriced or unknown. Verify actual fees with the service.

## dk new

`dk new TITLE [--file FILE|-]`

Create a note or draft under the current policy. Without a file, the EDITOR environment variable selects the editor for `dk new` and `dk edit`. It defaults to vi.

## dk add

For automatic `dk add` and `dk new`, pass `--agent --owner agent --value-assessment "$ASSESSMENT_JSON"`. Use the JSON object inside `value_assessment` in the [automatic save criteria](agents.en.md#automatic-save-criteria). `skipped` means no note or draft was written.

`dk add FILE|- [--title TITLE]`

Add Markdown from a file or stdin.

## dk import

`dk import [PATH...] [--recursive=false] [--dedup=false] [--sync] [--dry-run] [--embed] [--type TYPE] [--tags a,b]`

Recursive and deduplicated by default. Preview without writing. Reuse saved paths with `--sync`. `--embed` processes authorized content only. Use `--include` and `--exclude` for filename globs.

```sh
dk import README.md ./docs -space dayknow --dry-run
dk import README.md ./docs -space dayknow
dk review -space dayknow --batch
dk ls -space dayknow
dk search "DayKnow"
```

## dk sync

`dk sync [SPACE...] [--dry-run]`

Save one plan per destination, then replay it on demand. Changes follow the publication policy. Missing files stay in the library.


```sh
dk import ./docs -space web --sync
dk sync -space web --dry-run
dk sync -space web
dk sync --global --dry-run
dk duplicates --global --json
```

Omitting selectors syncs default only. `--global` skips spaces without plans and excludes personal unless explicitly added. `missing` identifies tracked files absent since the last successful scan. Older plans start tracking on their next successful non-preview run. An inaccessible root is an error. Paths are stored locally and appear in reports. New publications on non-preview syncs follow the embedding policy. Once approved, unchanged chunks of the same authorized note and model reuse vectors. Run `dk index -space web --embed` for pending chunks.

## dk duplicates

`dk duplicates [SPACE...]`

Group published notes with byte-identical bodies across selected spaces. The default is global. This command returns IDs, titles and sources without merging or deleting anything.

## Publication policy

Under `review.mode=smart`, ordinary submissions are matched within one space. Matching tasks and metadata reuse the receipt across changes to line endings, final newlines and tag or file order. Body case and indentation matter. Check `action` for `created`, `updated` or `duplicate` and `status` for actual publication.

With conflict detection and history enabled, a unique, current, low-risk note with the same title, origin and metadata can be extended in place. Preserve the full text and append on a new line. Match the task ID or, for notes without tasks, retain a matching Markdown top-level heading and existing body. The new revision keeps the ID and records `base_revision`. Pinned, imported and human-approved notes are excluded from implicit extensions. Divergent submissions, ambiguous titles and conflicting values for simple configuration keys go to review. Rules cannot detect every semantic contradiction. To replace text, read the current note and submit its ID and revision explicitly.

Use `dk config review.mode` or `dk status` to inspect the policy. The default is `smart` for all libraries. Use `dk config review.mode manual` to hold submissions, `dk config review.mode smart` for local checks or `dk config review.mode auto` for immediate publication. Changing the setting leaves pending drafts untouched. Retrieval settings are independent.

```yaml
review:
  mode: smart
  detect_sensitive: true
  detect_conflict: true
  required_tags: [review-required, critical]
  keep_history: true
```

- Smart applies to new notes, revisions, imports and sync. `detect_sensitive` controls whether findings require review. Scanning and masking remain active even when it is off. `detect_conflict` checks for different bodies under the same case-folded, whitespace-normalized title in one space. Semantic contradictions can go undetected.
- `dk config review.required_tags '["review-required","critical"]'` replaces the review tag list. Matching ignores case and an initial `#`. Protected tags apply independently. Resubmissions after rejection and automated edits to human-maintained notes or notes from another source require review. Unknown legacy authorship counts as human-maintained.
- Auto includes flagged content. Use it only with trusted writers. All modes enforce revision and pending draft checks. Outbound grants and sensitive data protection still apply. Publication follows the separate embedding policy. Authorized notes published by `import --embed` may be sent immediately.
- Inspect `status`, `review_mode`, `review_reason`, `review_required` and `next_action`. Smart and auto reuse receipts for identical submissions. For imports and sync inspect individual `items`. Previews, failures and missing inputs have no publication receipt.
- `--approve-all` is limited to unchanged, trusted CLI imports created in manual mode. Review flagged smart drafts individually.

## dk history

`dk history ID -space web` lists current and archived versions. `review.keep_history` defaults to true. Disabling it stops new snapshots and retains existing ones. Backups include archived bodies. Protect them accordingly. Search and MCP exclude archived versions.

`dk history ID -s web --rechecks [--json]` lists retained published rechecks, the latest manual verification of the current revision and up to 16 deferred attempts, newest first. Deferrals store a timestamp, revision, random handle, result and reason code locally. They leave content, deadlines and indexes unchanged.

## dk rollback

`dk rollback ID OLD_REV --revision CURRENT_REV -space web` submits a historical version under the current policy. Copy both full revisions from `dk history`. A stale base or pending revision blocks the write. Historical outbound grants are never restored.

## dk review

`dk review [ID] [--batch | --approve-all]`

List drafts. For an ID or --batch, enter publish, reject REASON or quit. Other input skips. JSON is read-only. `--approve-all` accepts unchanged imports made by the new CLI only. It requires one explicit destination, trusted imports and interactive confirmation. Exclude AI, conflicting or rejected drafts.

## dk edit

`dk edit ID [--file FILE|-] [--draft] [--title TITLE] [--revision REV]`

Propose a revision while preserving the published version or update a draft.

## dk archive

`dk archive ID` · `dk list --archived` · `dk show ID --archived` · `dk unarchive ID`

Resolve pending drafts first. Noninteractive archive and unarchive require a full ID and revision with `--yes --revision REV`. Archiving removes search entries and revokes remote permissions. Unarchiving retains the ID and history without restoring grants. Existing archived notes are available in place. Use `archived_notes` for counts.

## dk delete

`dk delete ID --dry-run [--json]` previews the archived revision, history count and same-space references. To proceed, run `dk delete ID` in a terminal and retype the full ID. No unattended confirmation, MCP deletion or space purge. This deletes local history and derived data. Other documents, backups and source files survive. Sync can import a surviving file again. After interrupted cleanup, preview and confirm again.

## dk issue list

`dk issue list [-s SPACE] [--kind conflict|superseded|due|missing|source_changed|changed|unknown]`

Smart holds a conflicting low-risk submission for review (`fact_conflict`). Rules compare explicit retry counts, review modes and simple numeric, Boolean or mode settings within one space and environment. They cannot establish arbitrary semantic contradictions. Published conflicts stay searchable with warnings. Context excludes both sides, including pinned notes. Scope-wide `excluded` counts may overlap. Run `dk sync` to detect missing or changed tracked files. A preview does not change validity.

## dk supersede

`dk supersede OLD NEW [--revision REV --new-revision REV]` retires OLD in favor of a published document in the same space. The relationship survives edits. Archiving or deleting NEW does not reactivate OLD. Use `dk supersede OLD --undo` to reverse it.

## dk verify

`dk verify ID --review-after YYYY-MM-DD --reason TEXT [--revision REV]` records local evidence and a future UTC review date (`next_review`) for the exact revision, preserving the original `review_after`. It cannot clear conflicts, supersession or source changes.

## dk ls

Use `dk list -s web` for one space. `-s` is short for `--space`.

`dk ls [SPACE...] [--draft | --stale | --archived] [--limit N] [--offset N] [--full-id]`

List published notes with scope hints on empty results. Sort with `--sort updated` or `--sort title`.

## dk show

Use `dk show ID --meta` to inspect matches or add `--json` for `data.sensitivity`. For a draft include `--draft`. Each finding gives the field, type and zero-based Unicode code point range `[start,end)` in the original field. Metadata can itself contain private text. Keep the output local.

`dk show ID [--raw | --links | --meta | --draft | --archived]`

Read formatted Markdown, raw text, links, metadata or a draft.

## dk search

`--smart` tries local search first. When local evidence is weak or the query asks for a comparison, it can send the original query for embedding if `remote.enabled` is true and authorized vectors are available. Reranking requires separate grants for at least two excerpts and is skipped when the leaders agree. Searches that include personal notes, quoted literals and detected sensitive queries stay local. Use `--keyword` to force a local search.

`search.smart.confidence_threshold` sets the local score needed to skip embedding. `minimum_similarity` filters vectors by cosine similarity. Both accept 0–1. Set `search.smart.auto_rerank` to false to skip reranking. Use `--explain` or JSON `meta.decision` to inspect the decision.

With `--explain`, a requested mode of `smart` and an actual mode of `keyword` mean Smart chose local retrieval. Check `meta.decision.reason` in JSON. `protected_tag` indicates a protected tag filter, `sensitive` a sensitive query, and `remote_disabled` a disabled remote service.

`dk search QUERY [SPACE...] [--cache] [--auto | --smart | --mode keyword|vector|hybrid|rerank|auto|smart | --use-policy] [--limit N]`

Use `--tags sensitive` to keep a note out of remote embedding and reranking, even with a grant. Local searches still find it. Queries with detected sensitive values stay local. Remote requests for authorized notes use masked content. Detection can miss sensitive material. Use `--keyword` for a confidential query.

New libraries start with keyword search. Shortcuts are `--keyword`, `--vector`, `--hybrid` and `--rerank`. Rerank includes hybrid. Remote modes allow sending the query and reranking uses separately authorized snippets only. Check actual mode and warnings.

### Disabling spelling corrections and adjusting search results

`--exact` limits matching to strict keywords. `--no-typo` disables local spelling corrections. `--snippet N` limits snippets (default 240), `--rerank-candidates N` controls rerank candidates (2–100, default 20) and `--explain` shows mode and fallback. Results display sources and sections. JSON v2 keeps full IDs. List and search support `--tags`, `--type`, `--task`, `--commit`, `--files`, `--lang` and `--offset N`. Match all tags, any file and a commit prefix. The zh/en heuristic detects Han characters in titles or text and can misclassify mixed-language documents.

Local keyword searches correct a single unambiguous English word from visible titles or tags. “How to use DayKnow” prioritizes introductory sections. JSON preserves `meta.query` and `meta.effective_query`. `--exact` skips both changes. Highlighting only affects terminal output. Remote modes may send the original query and authorized excerpts even without `--use-policy`.

```sh
dk search "DayKnow"
dk search "SDK" -space web -space api --limit 5
dk search "SQLite" --global --personal --json
```

Example query against empty default storage. In JSON v2, `scope: global` denotes the default storage key while `--global` is a selection.

```sh
dk search SQLite --default --keyword --json
```

```json
{"schema_version":2,"ok":true,"mode":"keyword","data":[],"warnings":[],"meta":{"query":"SQLite","requested_mode":"keyword","degraded":false,"returned":0,"suggestion":""}}
```

## dk context

`dk context [QUERY] [--current-only] [--task ID] [--commit SHA] [--limit N] [--tokens N] [--budget N] [--files a,b] [--use-policy | --hybrid | --rerank]`

Build a cited brief within character and estimated token budgets. Use `--use-policy` to apply `agent.retrieval` (keyword, hybrid, rerank or smart). The `search.mode` setting only affects `dk search`. Filter by task ID and commit prefix before ranking, including pinned notes. `--limit` caps citations.

For `dk context` and the SDK, `agent.tokens` defaults to 2000 estimated tokens. Override it with `--tokens`. MCP `get_context` uses 400 unless you supply `tokens`. All three also apply `budget` (1500 characters by default), including citations. The first limit reached stops output. Check `estimated_tokens` and `truncated` in the result. These estimates do not measure model billing.

Only current notes enter Markdown and `sources`. By default a query, matching file, task ID or commit prefix can also surface up to two local `reference_candidates`. The terminal prints them on stderr. Their titles and excerpts share a separate allowance of up to 160 estimated tokens and 640 characters, capped by the requested limits. `reference_estimated_tokens` reports their cost. Use `--current-only` to omit them.

Check `dk issue list --json` for all issues. The Git check compares committed blobs. For a named space the process must be in a checkout bound to that space. `repository_unavailable` means no matching checkout was found. After checking the code, use `dk edit ID --commit SHA --files path --review-after YYYY-MM-DD` to update a baseline. Extending a deadline with `dk verify` leaves Git and sync checks intact.

## dk index

Publication immediately updates local full-text search. With remote access and a space grant, newly published revisions can be embedded automatically and incur charges. The default `index.embedding.mode` is `smart`. Set `manual` to turn off automatic work. See [modes, retries and asynchronous processing](remote.en.md#space-grants-and-automatic-embedding).

In `dk stats --vectors --json`, `pending_chunks` includes all authorized missing chunks. The subset with recorded failures is `failed_chunks`.

`dk index [--dry-run] [--rebuild] [--embed [--failed]] [--workers N] [--batch-size N] [--rate N] [--retry=N]`

### Resuming embedding and retrying failed chunks

Refresh or rebuild FTS. Reuse authorized vectors with --embed. Workers, batch, rate and retries default to 2, 8, 4 and 2. `dk index --global` processes default and active named spaces sequentially, without a cross-space transaction. `--dry-run` reports current progress only. `dk index --embed --failed` retries only attempted failures still authorized for the current model and revision. It excludes unsent work. Use `--embed` alone to resume everything. After an interruption, run `dk index -space web --embed` to reuse saved vectors and process the remaining chunks. Cannot combine `--failed` with `--dry-run` or `--rebuild`.

## dk authorize

`dk authorize [ID] [--embed] [--rerank] [--revoke]`

Select a physical space for per-note grants. Named-space --embed covers current and future publications. Interactive grants only. `dk authorize -space web` reports grants and progress. Space-wide `--rerank` covers current and future published candidates. Note exclusions take precedence. Combined purposes require separate confirmations. Cancelling the second leaves the first in effect. Reading grants no outbound rights.

```sh
dk authorize -space dayknow --embed
dk index -space dayknow --embed
dk authorize FULL_ID -space dayknow --rerank
dk authorize -space dayknow
dk authorize -space dayknow --rerank --revoke
```

## dk export

`dk export DIR [SPACE...] [--format markdown|json] [--tags a,b] [--dry-run]`

Export published notes matching every specified tag. The default writes one Markdown file per note. JSON writes notes.json in a new directory. `--dry-run` counts without creating a directory. `--json` controls the command response only.

## dk backup

`dk backup DIR`

Full backups include private data. Protect the destination.

## dk restore

`dk restore BACKUP DIR`

Restore a trusted backup into a new directory.

## dk mcp

Version 1.3.0 starts the full hub with bare `dk mcp`. The optional `--hub` alias excludes explicit selectors. Check `list_spaces` and pass one writable space per submission. Use `--no-space-management` to disable create, rename, archive and restore, or `--read-only` to disable all writes. [Permissions](agents.en.md#knowledge-hub)

Configure your [MCP stdio client](agents.en.md#mcp-stdio) to launch `dk mcp`.

`dk mcp [--hub | --space NAME ... | --default | --global] [--read-only] [--no-space-management] [--allow-hybrid] [--allow-rerank]`

### MCP sessions and recheck permissions

Fixed multi-space MCP sessions are read-only. For example, `dk mcp --space web --space api` can retrieve historical leads from both projects. To submit a recheck, use a writable session for the original space. With the default hub, select a single writable destination from `list_spaces` for each update. With `dk mcp --space web`, omit the tool's space argument. The `--read-only` flag disables updates in either mode.

**Migrating from v1.2.0**  The historical rule was “Multi-space and private sessions are read-only”. Private access required both --personal and --allow-personal. Version 1.3.0 rejects these flags. Disable private connections. Removing their flags alone would start the full hub.

Use `--default` to retain read-only default storage. One existing named space permits scoped submissions. Multiple selectors and `--global` are read-only. MCP excludes personal storage. Rerank requires `--allow-hybrid`. Each call must opt in to remote modes. No approval, deletion or permission tools.

| Command | Scope | Tools |
| --- | --- | --- |
| `dk mcp` | Entire hub, targeted submissions and space management | 14 |
| `dk mcp --no-space-management` | Entire hub and targeted submissions | 10 |
| `dk mcp --read-only` | Live hub and queries only | 7 |
| `dk mcp --space web` | Existing project, queries and submissions | 9 |
| `dk mcp --default` | Default storage only, read-only | 6 |
| `dk mcp --global` or multiple selectors | Fixed selection, read-only | 6 |

Read-only always wins. Fixed connections never register missing names. Personal storage, config changes, approval, deletion and outbound grants are unavailable over MCP. An agent with separate shell access needs OS restrictions too.

## dk help

`dk help [COMMAND]`

Print command help.

## dk completion

`dk completion bash|zsh|fish|powershell [--no-descriptions]`

Generate shell completions.

### Local retrieval regression

Ordinary keyword search uses titles and Markdown headings to reorder the first 40 candidates and collapses copies differing only in prose blank lines, line endings and trailing spaces. `--explain` shows lexical match locations per result (`matches` in JSON), not model confidence. Use `--exact` for strict matches or select a source with `-space`. Run `go test ./internal/store -run TestManualRetrieval -count=1 -v` to compare top-five hits and mean reciprocal rank for 12 questions against bilingual manuals in a temporary library offline.
