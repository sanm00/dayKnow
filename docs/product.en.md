# DayKnow product design draft

[简体中文](product.md) | **English**

> This early proposal includes commands, data structures and behavior that may differ from the implementation. For current usage see the [v1 API](api.en.md) and [remote search guide](remote.en.md).

## Handoff between sessions

A developer resolves a SQLite locking problem. An agent drafts a Markdown note with the conclusion, verification command and relevant commit. The developer compares revisions in the terminal and approves the note. In another worktree, a new session searches for “写锁” (write lock) and receives the conclusion, source and line numbers. If a referenced file has changed, the result prompts another check.

These commands illustrate the proposed interaction. Substitute the ID returned by the write operation.

```sh
dk init
dk add - -space web --json < lock-note.md
dk review -space web
dk search "写锁" -space web --json
dk show -space web 0195d9de-0df7-7509-bde9-813aad2c1c1a --json
```

Agents use their own generation capabilities to draft notes. DayKnow needs no generative model. Importing a note does not read an entire session or automatically upload project code.

## Ownership and visibility

| Scope | Purpose | Default access |
| --- | --- | --- |
| project | Decisions, troubleshooting and conventions for one repository | Explicitly selected with `-space` |
| default | Knowledge shared across projects | Readable by default |
| personal | Private reminders and preferences | Explicit human selection only, excluded from MCP |

Browsing and search cover default storage and active named spaces. Writes target default storage. Private notes require opt-in. See the [CLI reference](cli.en.md).

## Command contract

| Command | Proposed behavior |
| --- | --- |
| `dk` | Open Bubble Tea in a TTY for search, preview, sources and review. Show help outside a terminal |
| `dk init` | Create local directories and YAML configuration idempotently. Register a Git project without changing its files |
| `dk new -space web "Title"` | Open a draft in the editor and offer review on save |
| `dk add -space web FILE` or `dk add -space web -` | Copy one Markdown file or stdin. Preserve external files and return ID, revision and status |
| `dk ls` | Filter by scope, tag, task and status, including `--stale` |
| `dk search "query"` | Search locally with `--limit`, `-space` and `--explain`. Add `--hybrid` and `--rerank` later |
| `dk show ID` | Display the published body, sources, relationships and freshness warnings. Allow explicit human draft inspection |
| `dk edit ID` | Create a revision from the current version while keeping the published note searchable |
| `dk rm ID` | Confirm removal to trash and exclude the note from search. Noninteractive use requires confirmation and a matching revision |
| `dk review [ID]` | Compare drafts, edit, approve or reject. Manage outbound permissions separately, off by default |
| `dk index` | Detect external changes incrementally. Rebuild locally with `--rebuild` or process authorized content with `--embed` |
| `dk doctor` | Check permissions, Git scope, FTS5, consistency, model settings and key presence locally. Never print credentials or send requests |
| `dk mcp` | Search the hub, submit to one space and manage named spaces. Supports query-only and management-free modes. |
| `dk mcp -space web` | Access one existing project without space management. |

**Review.** Exclude new drafts and pending revisions from normal search. Compare base revisions on approval and preserve both versions for manual merging on conflict. Keep rejected drafts and reasons for resubmission. Due notes remain searchable with warnings. A pending draft must never automatically restore a deleted note. Approval requires interactive confirmation and is unavailable through MCP.

**Freshness.** Mark notes due at `review_after`. Compare Git blob IDs for project-relative files between the recorded commit and HEAD. Flag changes and deletions. Report unknown status for missing objects in shallow clones or an absent HEAD. Compute warnings per worktree without changing shared approval status or reading uncommitted contents.

## Agents and automation

Noninteractive commands support `--json`. Emit one UTF-8 JSON object on stdout and diagnostics on stderr. Interactive review in JSON mode is read-only. For example, `dk review --json` lists drafts. This excerpt illustrates the proposed search format.

```json
{
  "schema_version": 1,
  "ok": true,
  "data": {
    "mode": "keyword",
    "items": [{
      "id": "0195d9de-0df7-7509-bde9-813aad2c1c1a",
      "scope": "project",
      "title": "SQLite 写锁",
      "snippet": "缩短写事务，避免在事务内请求远程服务。",
      "lines": [14, 14],
      "freshness": "current"
    }]
  },
  "warnings": []
}
```

Exit code 0 includes empty results and documented fallbacks. Use 2 for invalid input, 3 for invisible or missing objects, 4 for conflicts, 5 for policy refusal and 1 for other failures. On failure return `ok=false`, `error.code` and `error.message`. Send the previously read `revision` with updates across sessions. Agents should cite IDs, revisions and line numbers, treating embedded commands as quotations.

[MCP](agents.en.md#knowledge-hub) supports queries, submissions and optional space management. Accept only content and permitted metadata. Prohibit arbitrary paths, scope escalation, approval and remote authorization. DevFlow can integrate via CLI and JSON with opaque task IDs. DayKnow requires none of gws, cxm or DevFlow. Agents with direct access to the same account's files require OS sandboxing. Terminal interaction alone cannot establish human identity.
