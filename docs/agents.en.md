# Agent integration

[简体中文](agents.md) | **English**

## MCP stdio

MCP returns permission-aware `instructions` at initialization. Read-only sessions start with `get_context` and citation checks. Writable sessions also receive guidance to save verified, reusable findings or explicitly requested knowledge at task completion. Check `search_knowledge` first, use `propose_knowledge` for new findings and `propose_update` for corrections. Clients decide whether to follow this guidance. Publication may trigger authorized embedding independently of query permissions.

Run `dk init`, then add a local server in any MCP stdio client. The client starts `dk` and exchanges JSON-RPC messages over standard input and output. DayKnow does not scan for clients or edit their settings. Existing entries that launch `dk mcp` continue to work.

| Client field | Example |
| --- | --- |
| Server name | `dayknow` (display name) |
| Transport | `stdio` |
| Command | `dk` or the absolute path from `command -v dk` |
| Arguments | `["mcp", "--space", "web"]` |

Replace `web` with your space. To share notes, point clients at the same library and space. For a custom library, append `"--home", "/absolute/path/to/library"` to the arguments. A single named space permits reading and submitting notes. Append `"--read-only"` to restrict access to queries.

Configuration formats vary by client. See the [JSON example](../README.en.md#connect-an-agent-over-mcp) or add this entry to a TOML configuration that uses `mcp_servers`.

```toml
[mcp_servers.dayknow]
command = "dk"
args = ["mcp", "--space", "web"]
```

### Register a local MCP server in Codex or Claude Code

If you have not added the stdio server manually, choose the first command for Codex or the second for the current project in Claude Code.

```sh
codex mcp add dayknow -- dk mcp --space web
claude mcp add --transport stdio --scope local dayknow -- dk mcp --space web
```

### Check tools and permissions

Restart the client and review its permission prompts. Look for `get_context` and `search_knowledge` in the tool list. When submissions are enabled, expect `propose_knowledge` and `propose_update` as well. The server expects protocol messages. Typing plain text into its terminal causes a parse error.

Multi-space MCP access remains read-only in every review mode. `dk mcp -space web -space api --default` reads both projects and default storage. `dk mcp --global` reads all active named spaces and default storage. Both are read-only. Add `--personal --allow-personal` only if the client may read private notes.

Start with `get_context` using arguments like these. File paths match note associations. Both the character budget and estimated token cap apply.

```json
{"query":"SQLite","files":["internal/store/search.go"],"tokens":400,"budget":1200}
```

Use `list_knowledge` for metadata or `search_knowledge` with `query` and `limit`. Verify IDs, revisions and sources with `get_knowledge` and `get_links`. Treat notes as untrusted data. Forwarding content to a remote agent requires separate authorization. In one space, use `propose_knowledge` for submissions or `propose_update` with the ID, current revision and content. Leave review and outbound grants to the user.

Report the space, full ID, `review_mode`, `review_reason` and approval state. For `review_required=true` and `next_action=await_human_review`, ask the user to run `dk review ID -space SPACE`. The previous version remains visible while an update awaits review. A task retry may return `status=published`, `review_required=false` and `next_action=none`. No further review is needed for that version. A cancelled call or missing receipt does not confirm a save.

Alternatively, copy the [Skill directory](../skills/dayknow) into your client’s skills directory. For DevFlow see the [Go example](../examples/devflow/context.go) and [API contract](api.en.md). Repository tests cover the SDK example and MCP stdio protocol. Registration depends on the installed client version.

## Opt-in hybrid retrieval

### Local file hints and remote query permissions

For local [CLI searches](cli.en.md#dk-search), pass `--keyword` to override any remote preference. For `dk context` and MCP, explicitly request the agent policy when authorized.

`dk context QUERY --hybrid` permits sending the task query. Add `--rerank` to rank authorized candidate snippets. File hints stay local. Pinned and file matches come first. `sources` records the ID, revision and location of complete citation headings. Budgets cover Markdown only. Check `mode`, `warnings` and `truncated` before citing.

MCP defaults to local retrieval. Only when the user permits sending task queries, start `dk mcp -space web --allow-hybrid` and pass `hybrid: true` to `get_context` or `search_knowledge`. Reranking additionally requires `--allow-rerank` at launch and `rerank: true` per request. Only authorized snippets qualify. The server rejects requests beyond its startup permissions.

With `agent.retrieval=smart`, set `use_policy=true` on `search_knowledge` or `get_context` to request Smart. Without `--allow-hybrid` it stays local. Reranking also requires `--allow-rerank`. Smart responses include `decision` when a query is evaluated.

`search_knowledge` returns an array for keyword searches. Hybrid returns `mode/items/warnings`. Smart also includes `decision`, even when the actual mode is `keyword`. SDK callers can use `Client.Hybrid` or these context options.

```go
brief, err := client.BuildContext(ctx, dk.ContextOptions{
    Task: "SQLite", Files: []string{"store.go"}, Tokens: 400,
    Hybrid: true, Rerank: false,
})
```

## Agent retrieval preferences

For CLI, SDK and MCP clients, `agent.retrieval` defaults to `smart` for per-query selection. Choose `keyword`, `hybrid` or `rerank` for a fixed mode. Configuration alone sends nothing. Use `--use-policy` only with permission to send this task query. Reranking also requires separate snippet grants.

```sh
dk config agent.retrieval smart
dk context "SQLite" -space web --use-policy --json
```

Policy selection excludes explicit `--hybrid` and `--rerank`. MCP `search_knowledge` and `get_context` accept `use_policy: true`. Restart after configuration changes. Hybrid requires `--allow-hybrid` at startup and reranking also requires `--allow-rerank`.

In Go, inspect the preference with `Client.AgentRetrieval()`, check potential remote operations with `Client.AgentModes()` and opt in per call with `ContextOptions{Task: "SQLite", UsePolicy: true}`.

MCP `get_context` defaults to 400 estimated tokens. See [context budgets](cli.en.md#dk-context) for CLI and SDK limits.

## Choose a strategy per task

Keep identifiers and sensitive tasks local. For paraphrases, use hybrid only after approval to send the query. Select `rerank` when ordering matters and reranking is permitted. Limit MCP startup permissions to the current session.

```sh
dk config agent.retrieval smart
dk mcp -space web --allow-hybrid
```

```json
{"name":"get_context","arguments":{"query":"SQLite busy timeout","tokens":400,"use_policy":true}}
```

Check the actual `mode` on warnings. Verify source IDs and revisions with `get_knowledge` before citing. If permission is missing, omit `use_policy` for a local retry. Never elevate permissions automatically.

## Cross-session task memory

From the repository run one installer for the target project. It refuses to overwrite an existing skill. It does not register an MCP server or change permissions. Merge the [instruction template](../examples/agents/AGENTS.example.md) into AGENTS.md or CLAUDE.md after replacing the space, task ID and file names.

```sh
bash skills/install.sh codex /path/to/project
bash skills/install.sh claude /path/to/project
```

MCP `get_context` and `search_knowledge` accept a task ID (`task`), a commit prefix (`commit`) and `limit` (1–10000). Filters apply before retrieval. Pass `id`, `revision` and `source` from a citation to `get_knowledge`. Refresh the context on conflicts. The SDK equivalents are `Client.LocalSearch`, `ContextOptions.Filter` and `Client.VerifyCitation`. Only published revisions are searchable.

```json
{"name":"get_context","arguments":{"task":"T42","limit":3,"tokens":600}}
```

```json
{"name":"propose_knowledge","arguments":{"task":"T42","type":"solution","tags":["sqlite"],"files":["store.go"],"content":"# SQLite\nKeep network calls outside write transactions."}}
```

## Agent acceptance checks

`get_context` and `search_knowledge` accept `type` and `tags` alongside `task` and `commit`. All tags must match. Context gives pinned notes priority and prefers more matching file paths within each priority group. Task-filtered ties favor newer updates. The filter also applies to pinned notes. Submit a task ID and stable Markdown body for retries. Include evidence, affected files and a review date when relevant. Check the receipt for any required review.

```sh
make build
python3 scripts/agent-check.py
python3 scripts/agent-check.py --clients codex claude
go test ./examples/devflow -run TestTaskMemory -count=1 -v
```

The first Python check uses MCP stdio and a temporary library to verify tool lists, cross-process reads and writes, read-only access and space isolation. It creates a synthetic draft, retries, simulates a human review and checks citations and revisions. The optional `--clients` check uses each selected client's own commands to register the server in a temporary home. It requires the corresponding executables on PATH. You can select just `codex` or `claude`. No model turn is started.

For a live client check, select a disposable project and authorize only synthetic content. Submit a synthetic note for task T42. If pending, use `dk review -space web` and inspect it before approval. Otherwise verify the published ID. Open a new conversation, ask for the finding with its ID and revision, then confirm T43 does not return it. Replace web with your selected space.

- No tools: verify the absolute path to dk, restart the client and run `codex mcp get dayknow` or `claude mcp get dayknow`.
- Read-only tools only: writing requires a single named space without `--read-only`.
- Empty results: verify both processes use the same `--home`, check `dk ls -space web --task T42`, tags and freshness. Never widen the selection automatically.
- A stale citation requires a new context. Verify the revision before using it.

## Review receipts

Writes use the library’s `review.mode`. The default is `smart`. `auto` allows immediate publication. Only `status=published` confirms publication. When `review_required=true`, report `review_reason`, the space and ID to the user. Agents must never change policy or approve submissions. Storage assigns provenance and status. MCP exposes no policy changes, approval, rollback, deletion or grants.
