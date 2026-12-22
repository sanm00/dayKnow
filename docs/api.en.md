# DayKnow integration contract

[简体中文](api.md) | **English**

## Go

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
fmt.Println(draft.ID)
```

The caller provides a context and handles errors. Empty Home uses ~/.dayknow.
Set Home explicitly to match a custom CLI home. Select spaces explicitly. `dk.Options{Spaces: []string{"web", "api"}, IncludeDefault: true}` reads both spaces and default storage in read-only mode. Empty options read default storage. The legacy WorkDir accepts a Git path and is mutually exclusive with Spaces.

| Method | Contract |
| --- | --- |
| List(ctx) | Published notes in the selected sources, including content |
| Get(ctx, id) | One visible approved revision |
| Search(ctx, SearchOptions) | Local hits with metadata and snippets. Set Query, Scope and Limit |
| Hybrid(ctx, SearchOptions, rerank) | Permits remote query processing. Check Mode, Items and Warnings |
| BuildContext(ctx, ContextOptions) | Task keywords, Files, Budget in code points and Tokens as a local estimate |
| Propose(ctx, Proposal) | Creates a new draft |
| ProposeUpdate(ctx, id, revision, proposal) | Submit the complete replacement Proposal. Start from the published note's Proposal to retain its metadata |
| Import(ctx, paths, opts) | Copy local Markdown into drafts. Check ImportReport.Failed even when err is nil |
| Close() | Release the database connection |

Use errors.Is with ErrInvalid, ErrNotFound and ErrConflict. Re-read after
a conflict. Never silently retry with an updated revision. The SDK has no
approval, grant, or deletion methods.

### Bulk import

Relative input paths resolve from the calling process. Spaces selects the destination. The zero value of ImportOptions enables recursion and deduplication. Set Shallow or AllowDuplicates to override these defaults. Remove DryRun after reviewing the plan. SDK imports reject personal scope. MCP has no filesystem import tool.

```go
report, err := client.Import(ctx, []string{"./docs", "./README.md"}, dk.ImportOptions{
    Scope: "project", Tags: []string{"guide"}, DryRun: true,
})
if err != nil { return err }
if report.Failed > 0 { return fmt.Errorf("%d import errors", report.Failed) }
```

`Client.Links(ctx, id)` returns references, backlinks and recommendations in the selected sources. `ImportOptions{Sync:true}` remembers sources. Pass nil paths to rescan. The `SpaceReferences` example builds a DevFlow task context across explicit spaces.

`ImportOptions{Embed:true}` requires an explicitly selected space with an existing grant. Matching published notes may trigger remote requests. Drafts wait for human publication. Check `report.Embedding.Failed` when `report.Embedding` is non-nil. Sync does not persist this option.

## CLI and JSON

`dk search OAuth -space web -space api --default` combines both projects and default storage. In JSON v2, `scope: global` still identifies physical default storage. Use SDK `AllSpaces: true` for default storage plus active named spaces and `IncludePersonal: true` for explicit private reads.

Run `dk COMMAND --help` for the available flags. Use `--json` for automation.
Keep IDs as opaque strings. A successful search without hits returns the following shape.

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
review_after, pinned, updated_at, base_revision and rejection. Scope comes
from the parent directory. Revision is the SHA-256 of the exact file bytes.
Imports preserve the input as body text. They never interpret input front
matter as policy. Review records under approvals bind the approved version.
A draft can be rejected with a reason and edited for resubmission. When an
update is approved the previous published body is replaced. Keep backups
for historical versions. Trash preserves the note and receipt, clears remote
permissions and supports restoration. Rebuild the index after a disk error.
A receipt mismatch excludes a note from search. Restore known-good files
from backup or import a fresh draft rather than editing receipts.

## MCP

Initialize first. Use one explicit space to enable draft proposals. With multiple spaces or `--global` only the five read tools are exposed.

```json
{"mcpServers":{"dayknow":{"command":"dk","args":["mcp","-space","web"]}}}
```

Tools are get_context(query?, tokens?, budget?, files?, hybrid?, rerank?), list_knowledge(), search_knowledge(query, limit?, hybrid?, rerank?),
get_knowledge(id), get_links(id), propose_knowledge(content), and propose_update(id, revision,
content). Writes are project drafts only. The service does not run a listener
or allow arbitrary file reads. Review proposed content in a local terminal.
Client applications remain responsible for any forwarding of tool results.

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

Hybrid `search_knowledge` returns `mode/items/warnings`. Local search retains its array response. SDK callers can use `Client.Hybrid` or these context options.

```go
brief, err := client.BuildContext(ctx, dk.ContextOptions{
    Task: "SQLite", Files: []string{"store.go"}, Tokens: 400,
    Hybrid: true, Rerank: false,
})
```

## Agent retrieval preference

`agent.retrieval` accepts `keyword` (default), `hybrid` or `rerank`. Configuration alone sends nothing. Use `--use-policy` only with permission to send this task query. Reranking also requires separate snippet grants.

```sh
dk config agent.retrieval rerank
dk context "SQLite" -space web --use-policy --json
```

Policy selection excludes explicit `--hybrid` and `--rerank`. MCP `search_knowledge` and `get_context` accept `use_policy: true`. Restart after configuration changes. Hybrid requires `--allow-hybrid` at startup and reranking also requires `--allow-rerank`.

In Go, inspect the preference with `Client.AgentModes()` and opt in per call with `ContextOptions{Task: "SQLite", UsePolicy: true}`.

## DevFlow task permissions

The sample adapter checks the configured mode against task permissions before retrieval. Excess permissions return `dk.ErrInvalid`. This example allows hybrid but excludes reranking.

```go
brief, err := devflow.PolicyReferences(ctx, home, []string{"web", "api"}, "SQLite", nil, true, false)
```

```sh
go test ./examples/devflow -run TestPolicyReferences
```

## Citation verification

MCP `get_context` and `search_knowledge` accept a task ID (`task`), a commit prefix (`commit`) and `limit` (1–10000). Filters apply before retrieval. Pass `id`, `revision` and `source` from a citation to `get_knowledge`. Refresh the context on conflicts. The SDK equivalents are `Client.LocalSearch`, `ContextOptions.Filter` and `Client.VerifyCitation`. A draft is visible to retrieval only after human approval.

```json
{"name":"get_context","arguments":{"task":"T42","limit":3,"tokens":600}}
```

```json
{"name":"propose_knowledge","arguments":{"task":"T42","type":"solution","tags":["sqlite"],"files":["store.go"],"content":"# SQLite\nKeep network calls outside write transactions."}}
```

## DevFlow task memory

The [SDK adapter](../examples/devflow/memory.go) reads approved task references across explicit spaces and writes a draft to one selected destination. Run `go test ./examples/devflow -run TestTaskMemory -v` for the offline workflow.

`TaskMemory.Start` verifies citations. `Finish` uses `Client.ProposeTask` with a nonempty task ID. The same project, task ID and exact Markdown body share a receipt even across concurrent retries. MCP `propose_knowledge` uses this behavior when given a task. Existing metadata stays unchanged. Read the published version with `Get`. Rejected or stale matches return a conflict. Human review is still required.

## Agent acceptance checks

`get_context` and `search_knowledge` accept `type` and `tags` alongside `task` and `commit`. All tags must match. Context gives pinned notes priority and prefers more matching file paths within each priority group. Task-filtered ties favor newer updates. The filter also applies to pinned notes. Submit a task ID and stable Markdown body for retries. Include evidence, affected files and a review date when relevant. Human review still gates publication.
