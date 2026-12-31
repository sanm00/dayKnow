# DayKnow integration contract

[简体中文](api.md) | **English**

## Go

`Proposal.Owner` accepts `user` (default) or `agent`. Edits retain ownership. Use `NoteFilter.Owner` with `user`, `agent`, or `all`. Unassigned legacy entries report `unknown`. `Citation.Owner` is verified when supplied. For project writes, resolve a local key with `Hub.SuggestedSpace` and use `Hub.CheckedView(ctx, space, revision, key)` to recheck the binding on submission.

MCP and SDK note reads and write receipts mask detected values by default. When `redacted=true`, placeholders such as `[EMAIL]` replace values. Do not use the displayed text as a full replacement. An agent revision of a masked note returns `ErrRedacted` and requires local editing. Original citation IDs and revisions remain valid. [Masking details](remote.en.md#automatic-masking).

Sensitive space names appear as stable aliases in hub and fixed responses. In the hub, copy `space` from `list_spaces` and pass each citation’s `source` back unchanged. Local CLI and fixed connection startup arguments still use original names. Aliases grant no permissions. Refresh the selector and revision before renaming, archiving or restoring a space. Agent task and tag filters cannot select hidden values by guessing their originals or using placeholders.

Import `github.com/sanm00/dayKnow` as `dk`. Go module paths are case-sensitive.
Use a local Go workspace until the version you need has a published Git tag.
The [DevFlow example](../examples/devflow/context.go) is compiled during tests.

```go
opts := dk.Options{Home: libraryDirectory, Spaces: []string{"web"}}
if err := dk.Init(ctx, opts); err != nil { return err }
client, err := dk.Open(ctx, opts)
if err != nil { return err }
defer client.Close()
draft, err := client.Propose(ctx, dk.Proposal{
    Scope: "project", Type: "decision", Title: "SQLite",
    Content: "Keep transactions short.", Tags: []string{"db"},
})
if err != nil { return err }
fmt.Println(draft.ID, draft.Status, draft.ReviewRequired, draft.NextAction)
```

The caller provides a context and handles errors. Empty Home uses ~/.dayknow.
Set Home explicitly to match a custom CLI home. Select spaces explicitly. `dk.Options{Spaces: []string{"web", "api"}, IncludeDefault: true}` reads both spaces and default storage in read-only mode. Empty options read default storage. The legacy WorkDir accepts a Git path and is mutually exclusive with Spaces.

| Method | Contract |
| --- | --- |
| List(ctx) | Published notes in the selected sources, including content |
| Get(ctx, id) | One visible approved revision |
| Search(ctx, SearchOptions) | Local hits with metadata and snippets. Set Query, Scope and Limit |
| Smart(ctx, SearchOptions, SmartPolicy) | Local by default. Inspect Results.Mode and Results.Decision for the selected route and request counts. |
| Hybrid(ctx, SearchOptions, rerank) | Permits remote query processing. Check Mode, Items and Warnings |
| BuildContext(ctx, ContextOptions) | Task keywords, Files, Budget in code points and Tokens as a local estimate |
| Propose(ctx, Proposal) | Submit a note under the library policy |
| ProposeUpdate(ctx, id, revision, proposal) | Submit the complete replacement Proposal. Start from the published note's Proposal to retain its metadata |
| Import(ctx, paths, opts) | Apply the library policy to local Markdown. Check ImportReport.Failed even when err is nil |
| Close() | Release the database connection |

Use errors.Is with ErrInvalid, ErrNotFound and ErrConflict. Re-read after
a conflict. Never silently retry with an updated revision. The SDK has no
approval, grant, or deletion methods.

### Bulk import with the Go SDK

Relative input paths resolve from the calling process. Spaces selects the destination. The zero value of ImportOptions enables recursion and deduplication. Set Shallow or AllowDuplicates to override these defaults. Remove DryRun after reviewing the plan. SDK imports reject personal scope. MCP has no filesystem import tool.

#### Check import results

An SDK import can succeed for some files and fail for others. Check `ImportReport.Failed` even when `err` is nil. For per-file failures, inspect `Path` and `Error` in `report.Items`. After a real import, use the receipt on each successful write to distinguish published notes from pending drafts.

```go
report, err := client.Import(ctx, []string{"./docs", "./README.md"}, dk.ImportOptions{
    Scope: "project", Tags: []string{"guide"}, DryRun: true,
})
if err != nil { return err }
if report.Failed > 0 {
    for _, item := range report.Items {
        if item.Error != "" { log.Printf("%s: %s", item.Path, item.Error) }
    }
    return fmt.Errorf("%d import errors", report.Failed)
}
```

`Client.Links(ctx, id)` returns references, backlinks and recommendations in the selected sources. `ImportOptions{Sync:true}` remembers sources. Pass nil paths to rescan. The `SpaceReferences` example builds a DevFlow task context across explicit spaces.

`ImportOptions{Embed:true}` requires an explicitly selected space with an existing grant. Matching published notes may trigger remote requests. Drafts wait for human publication. Check `report.Embedding.Failed` when `report.Embedding` is non-nil. Sync does not persist this option.

## CLI and JSON

`dk search` uses `search.mode` unless overridden. For Smart, `meta.requested_mode` is `smart`, `mode` records the actual route and `meta.decision` explains it. Use `--keyword` for local-only scripts.

`dk stats --usage --json` returns an object keyed by endpoint under `data`. See the [CLI reference](cli.en.md#dk-stats) for `token_status` and billing limits.

`dk search OAuth -space web -space api --default` combines both projects and default storage. In JSON v2, `scope: global` still identifies physical default storage. Use SDK `AllSpaces: true` for default storage plus active named spaces and `IncludePersonal: true` for explicit private reads.

Run `dk COMMAND --help` for the available flags. Use `--json` for automation.
Keep IDs as opaque strings. A successful `--keyword` search without hits returns the following shape.

```json
{"schema_version":2,"ok":true,"mode":"keyword","data":[],"warnings":[],"meta":{"query":"SQLite","requested_mode":"keyword","degraded":false,"returned":0,"suggestion":""}}
```

Search returns an array, show and review ID return one note, review and ls
return metadata arrays. Hybrid search also reports mode. Context returns
markdown, estimated_tokens and truncated. Tokens are estimated by counting
four ASCII letters, digits or spaces per unit and one unit per other code
point. The estimate is approximate and may split a long citation or document.
The default character cap also applies. Pinned and file-related notes take
priority, followed by keyword results. A task is a search expression, so
use concise keywords. Inspect fresh versions with show before relying on them.

```json
{"schema_version":2,"ok":false,"error":{"code":"conflict","message":"revision conflict"}}
```

Exit codes are 0 for success including documented fallback, 1 for general
failure, 2 for invalid input, 3 for a missing visible note and 4 for a conflict.
Help, version, interactive screens and MCP have their own output conventions.
Empty search results are successful. Update scripts for CLI JSON v2.

### Markdown and recovery

The YAML header stores id, title, type, optional tags, task, commit, files,
review_after, recheck_reason, recheck_result, pinned, updated_at, base_revision, rejection, origin, review_mode and review_reason. Scope comes
from the parent directory. Revision is the SHA-256 of the exact file bytes.
Imports preserve the input as body text. They never interpret input front
matter as policy. Review records under approvals bind the approved version.
A draft can be rejected with a reason and edited for resubmission. When an
update is approved the previous published body is replaced. By default `dk history ID` lists archived
versions. Archiving preserves the note and receipt and revokes outbound grants. Only the interactive CLI can permanently delete an archived document. Rebuild the index after a disk error.
A receipt mismatch excludes a note from search. Restore known-good files
from backup or import a fresh draft rather than editing receipts.

## MCP

Automatic writes with `Owner: "agent"` require `Proposal.ValueAssessment` on `Client.Propose` and `Client.ProposeTask`. Use `ValueAssessment.Evaluate()` for a local preview. `Status == "skipped"` returns `SkipReason` and no ID. See the [automatic save criteria](agents.en.md#automatic-save-criteria).

The hub exposes seven read tools, three knowledge write tools and four space management tools with `dk mcp`. See the [permissions table](cli.en.md#dk-mcp). Copy the exact `space` from `list_spaces` for writes. Read-only mode hides all mutations. In Go use `dk.OpenHub(ctx, home)`. Call `hub.Spaces(ctx)` or `hub.View(ctx, space)` for a fresh selection. An empty string returns merged read-only access. Submit with `Scope: "global"` for `default` or `Scope: "project"` for named spaces. Views share the connection. Use `hub.ArchivedSpaces(ctx)` to list restoration targets. Call `hub.ChangeSpace(ctx, action, space, revision, newName)` with `create`, `rename`, `archive` or `restore`. Pass a new name and empty revision for creation, otherwise copy the listed selector and space revision. Only rename takes a nonempty newName. Close the hub when done.

Initialize first. Outside hub mode use one existing named space to enable proposals. With multiple spaces or `--global`, earlier clients saw only the five read tools. These sessions now also expose the read-only `check_task_reviews`.

```json
{"mcpServers":{"dayknow":{"command":"dk","args":["mcp","-space","web"]}}}
```

The SDK separates `ContextResult.ReferenceCandidates` from citations. Set `ContextOptions.Filter.CurrentOnly` or MCP `current_only` to omit them. `evidence_state` reports the Git check (`none`, `verified`, `changed`, `unavailable`), with `evidence_reason` for diagnostics. Check every entry in `issues` even when `freshness` says `due`. Use `Client.ProposeRecheck(ctx, id, revision, content, dk.Recheck{Reason: evidence, ReviewAfter: date})` after verifying an agent note. Optional `Commit` and `Files` replace the baseline. [Recheck workflow](agents.en.md#rechecking-a-memory).

`verification_source` distinguishes agent submissions (`agent`) from local verification records (`local`). Neither proves human approval. Keep `target := candidate.ReviewTarget()` for each relevant lead. After a successful submission set `target.SubmittedID, target.SubmittedRevision = receipt.ID, receipt.Revision`. For blocked attempts use `Client.DeferRecheck(ctx, target, reason)` on the original writable space. At task end call `Client.CheckReview(ctx, target)`. Only an exact receipt can report a pending or published recheck.

Tools are get_context(query?, current_only?, tokens?, budget?, files?, use_policy?, hybrid?, rerank?), list_knowledge(), search_knowledge(query, limit?, use_policy?, hybrid?, rerank?),
get_knowledge(id), get_links(id), propose_knowledge(content, owner?, value_assessment?), and propose_update(id, revision,
content, verification_reason?, review_after?, commit?, files?). Project writes follow the local review policy. The service does not run a listener
or allow arbitrary file reads. Review pending content in a local terminal.
Client applications remain responsible for any forwarding of tool results.

### Managing spaces

Only the full hub exposes the following tools. The built-in guidance allows creation when project ownership is clear and both active and archived lists were checked. Ask when uncertain. Rename, archive and restore require an explicit user request under this guidance. The server checks scope, name, state and revision. Use client approval controls to enforce human confirmation.

| Tool | Arguments |
| --- | --- |
| `create_space` | `{"name":"web"}` |
| `rename_space` | `{"space":"web","revision":"…","new_name":"site"}` |
| `archive_space` | `{"space":"site","revision":"…"}` |
| `restore_space` | `{"space":"site","revision":"…"}` |

Use `list_spaces` for active targets and `list_spaces({"archived":true})` for restore. Copy the current space revision from a row with `manageable=true`. Refresh after each change or conflict. A note revision is separate. Default storage accepts submissions but has no lifecycle operations. New names exclude paths, `default`, `global`, `personal` and the `space=` prefix. Archive hides content without deleting it. Restore keeps the original identity, notes and grants.

Hub changes write a local `space-audit.jsonl` under the library directory. It records time, action, selector, revision and outcome without note content. A lone `pending` entry means check the catalog before retrying. If the initial record fails, the catalog stays unchanged.

## Batch embedding in Go

Call `client.EmbeddingProgress(ctx)` on a client with one explicit space for statistics. `client.Embed` uses existing grants. Neither method grants access. MCP exposes neither method.

```go
result, err := client.Embed(ctx, dk.EmbedOptions{
    Workers: 2, BatchSize: 8, Rate: 4, Retries: 2,
    Progress: func(p dk.EmbedReport) { log.Printf("%d/%d", p.Ready, p.Total) },
})
if err != nil {
    log.Printf("ready=%d remaining=%d error=%v", result.Ready, result.Failed, err)
}
```

Live terminal progress goes to stderr. JSON `data` includes eligible `total_chunks`, existing `cached_chunks`, ready `embedded_chunks` including cache hits, unfinished `failed_chunks` including unsent chunks, `requests`, `retries` and `reported_tokens` (zero if omitted). Batch failures retain partial progress. Fix the issue and repeat the command to reuse committed batches.

## Opt-in hybrid retrieval

`dk context QUERY --hybrid` permits sending the task query. Add `--rerank` to rank authorized candidate snippets. File hints stay local. Pinned and file matches come first. `sources` records the ID, revision and location of complete citation headings. Budgets cover Markdown only. Check `mode`, `warnings` and `truncated` before citing.

MCP defaults to local retrieval. Only when the user permits sending task queries, start `dk mcp -space web --allow-hybrid` and pass `hybrid: true` to `get_context` or `search_knowledge`. Reranking additionally requires `--allow-rerank` at launch and `rerank: true` per request. Only authorized snippets qualify. The server rejects requests beyond its startup permissions.

In v1.4.0 every successful MCP response declares an object output schema. Read `structuredContent.items` for `list_spaces`, `list_knowledge` and `search_knowledge`, including empty lists (`{"items":[]}`). Search includes `mode` and may include `warnings` and a Smart `decision`. Clients using v1.3.0 arrays must migrate. Check `issues`, `conflicts` and `superseded_by` before citing a search hit. `get_context` excludes non-current notes from cited Markdown and reports counts by reason in `excluded` across the filtered scope.

 SDK callers can use `Client.Hybrid` or these context options.

```go
brief, err := client.BuildContext(ctx, dk.ContextOptions{
    Task: "SQLite", Files: []string{"store.go"}, Tokens: 400,
    Hybrid: true, Rerank: false,
})
```

## Agent retrieval preference

For local Smart questions, a result marked `example_for` shows how to call an API mentioned in the first answer. It comes from another section of the same note and revision. At most one example appears after the other results if there is room within the limit. Quiet output and context citations list the note once.

`Client.Smart(ctx, options, dk.SmartPolicy{})` is local. Set `AllowHybrid` only for an approved query and additionally `AllowRerank` for authorized excerpts. Pass a policy pointer in `ContextOptions.Smart` for the same limits. Inspect `Results.Decision` for request counts.

`agent.retrieval` defaults to `smart` and also accepts `keyword`, `hybrid` or `rerank`. Configuration alone sends nothing. Use `--use-policy` only with permission to send this task query. Reranking also requires separate snippet grants.

```sh
dk config agent.retrieval smart
dk context "SQLite" -space web --use-policy --json
```

Policy selection excludes explicit `--hybrid` and `--rerank`. MCP `search_knowledge` and `get_context` accept `use_policy: true`. Restart after configuration changes. Hybrid requires `--allow-hybrid` at startup and reranking also requires `--allow-rerank`.

In Go, read the policy name with `Client.AgentRetrieval()`, check potential remote operations with `Client.AgentModes()` and opt in per call with `ContextOptions{Task: "SQLite", UsePolicy: true}`.

## DevFlow task permissions

The sample adapter checks the configured mode against task permissions before retrieval. Fixed modes exceeding the task permissions return `dk.ErrInvalid`. Smart stays within the supplied limits. This example allows hybrid but excludes reranking.

```go
brief, err := devflow.PolicyReferences(ctx, home, []string{"web", "api"}, "SQLite", nil, true, false)
```

```sh
go test ./examples/devflow -run TestPolicyReferences
```

## Citation verification

MCP `get_context` and `search_knowledge` accept a task ID (`task`), a commit prefix (`commit`) and `limit` (1–10000). Filters apply before retrieval. Pass `id`, `revision` and `source` from a citation to `get_knowledge`. Refresh the context on conflicts. The SDK equivalents are `Client.LocalSearch`, `ContextOptions.Filter` and `Client.VerifyCitation`. Only published revisions are searchable.

```json
{"name":"get_context","arguments":{"task":"T42","limit":3,"tokens":600}}
```

MCP `propose_knowledge` defaults to `owner=agent` when omitted. Pass `owner=user` for explicit user requests. Edits retain ownership. The example shows a user request on a fixed project connection. In hub mode also supply the exact `space` and recheck the project binding.

```json
{"name":"propose_knowledge","arguments":{"owner":"user","task":"T42","type":"solution","tags":["sqlite"],"files":["store.go"],"content":"# SQLite\nKeep network calls outside write transactions."}}
```

## DevFlow task memory

The [SDK adapter](../examples/devflow/memory.go) reads approved task references across explicit spaces and submits a note to one selected destination. Run `go test ./examples/devflow -run TestTaskMemory -v` for the offline workflow.

Use `FinishWithReviews` to check selected leads at task end. Leave both destination and body empty for a check alone. An unavailable lead does not block an independent submission.

`TaskMemory.Start` verifies citations. `Finish` uses `Client.ProposeTask` with a nonempty task ID. Keep the same project, task ID, metadata and exact Markdown body to reuse a receipt across concurrent retries. MCP `propose_knowledge` uses this behavior when given a task. Existing metadata stays unchanged. Read the published version with `Get`. Rejected or stale matches return a conflict. Pending drafts still require review.

## Agent acceptance checks

`get_context` and `search_knowledge` accept `type` and `tags` alongside `task` and `commit`. All tags must match. Context gives pinned notes priority and prefers more matching file paths within each priority group. Task-filtered ties favor newer updates. The filter also applies to pinned notes. Submit a task ID and stable Markdown body for retries. Include evidence, affected files and a review date when relevant. Check the receipt for any required review.

## Review receipts

Writes use the library’s `review.mode`. The default is `smart`. `auto` allows immediate publication. Only `status=published` confirms publication. When `review_required=true`, report `review_reason`, the space and ID to the user. Agents must never change policy or approve submissions. Storage assigns provenance and status. MCP exposes no policy changes, approval, rollback, deletion or grants.

Submission receipts distinguish `created`, `updated` and `duplicate` via `action`. Publication and vector completion are independent. Authorized spaces can embed automatically on publication. `Close()` waits for in-process jobs.
