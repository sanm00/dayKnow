# DayKnow architecture draft

[简体中文](architecture.md) | **English**

> This early proposal includes commands, data structures and behavior that may differ from the implementation. For current usage see the [v1 API](api.en.md) and [remote search guide](remote.en.md).

## Boundaries and storage

One Go executable provides a Cobra CLI, a Bubble Tea and Glamour TUI and a stdio MCP server. Shared services check scope, review state and permissions. Proposed interfaces include ProjectResolver, NoteStore, Index, Embedder and Reranker. Evaluate goldmark for Markdown and modernc.org/sqlite for pure Go SQLite. Test FTS5, concurrency and binary size on target platforms before pinning versions. No daemon is required.

```text
~/.dayknow/
  config.yaml
  spaces.json
  sync/<owner>.json
  notes/{global,personal,project-<key>}/
  drafts/<owner>/
  trash/<owner>/
  decisions/<owner>.json
  deleting/<owner>/
  approvals/<owner>/
  grants/<owner>/
  index.sqlite
```

The single archive uses the existing `trash` directory. `decisions` stores supersession and verification records. `deleting` holds receipts during irreversible cleanup. Backups include all three.

Use 0700 for directories and 0600 for files. Markdown stores content and metadata. Separate local policy files hold approval digests and outbound grants. Back up these files. SQLite can be discarded. Deny outbound use if grants are missing and require review if an approval digest is absent.

`spaces.json` maps names and archive status to stable directory keys. On first write a bare `-space` name defaults to `project-name-` plus its SHA-256 digest. Only explicit Git paths use the legacy key derived from the canonical Git common directory. Combined reads filter by the selected owners before applying the result limit. All writes require a single destination.

In 1.5.0, `bindings.json` maps opaque local project keys to stable space IDs. CLI creation targets registered names. `owner` in note metadata means user or agent. The internal SQLite owner key still identifies storage.

### Managed Markdown example

```markdown
---
id: 0195d9de-0df7-7509-bde9-813aad2c1c1a
title: SQLite write locks
tags: [sqlite, concurrency]
author_kind: agent
review_after: "2027-06-30"
task: DEV-42
commit: "0123456789abcdef0123456789abcdef01234567"
files: [internal/index/store.go]
related: []
---

## Resolution
Keep write transactions short and avoid remote calls inside them.
```

The commit above is a placeholder. DayKnow generates IDs, paths determine scope and content cannot grant privileges. Hash the exact file bytes with SHA-256 for revisions. Drafts include source, base revision and rejection reason. Store stable IDs in related, resolve ordinary relative links within the scope and preserve unresolved text. Show backlinks only for visible targets.

### Writes and recovery

1. Serialize writes with a library file lock. Run editors and remote calls outside the lock. Recheck revisions on commit and reject duplicate IDs, path escapes and symlinks.
2. Store drafts separately. On approval, sync a temporary file in the destination directory, rename atomically, update the scope/ID/revision approval digest in grants.yaml and update SQLite in a transaction. Never inherit grants across revisions. Move deleted notes out of the published directory first.
3. Files and database transactions can finish separately. Rescan disk after interruption and flag mismatches for review. Recheck files and revisions before returning results or sending data. Reject deleted, changed or invisible hits. Detect external edits with `dk index`. Rebuilding cannot grant approval or access the network.
4. Use WAL, foreign keys and a bounded busy timeout. Skip unchanged digests and parser versions. Clean up missing entries only after scanning the entire scope successfully. Isolate and report parse errors. Rebuild derived tables transactionally under the write lock, rolling back on failure.

## Index and retrieval

| Derived table | Fields and constraints |
| --- | --- |
| notes | Primary key id, scope, project_id, path, revision, title, review_after and parser_version |
| chunks | rowid, note_id, ordinal, heading, start_line, end_line and input_hash. Unique ordinal within a note |
| chunks_fts | Share rowid with chunks. Update title, tags, body, han_pairs and han_chars within the same transaction |
| links | source_id, kind and target for tasks, files, commits, notes and backlinks |
| vectors | Composite key of space_id and input_hash, dimension and float32 BLOB. Read through authorized chunk mappings |

**Chunking.** Prefer intact headings, paragraphs, lists and fenced blocks. Start with 800 Unicode code points and at most 80 overlapping points. Split oversized code by line, then by code point. Retain heading paths and inclusive one-based line numbers in the original file, including front matter. Check remote token limits separately from character counts.

**Keywords.** Normalize Unicode and case consistently. Preserve identifiers and their components. Index ordered Han bigrams and unigrams separately with boundary markers. Use bigram phrases for longer queries and unigrams for single characters. Combine Chinese and English segments with AND. Bind parameters and escape FTS expressions instead of accepting raw MATCH syntax. Start BM25 weights at 5, 3, 1, 1, 1 in ascending score order. Display the source text.

**Hybrid retrieval.** The following values are starting points for evaluation.

1. Filter both channels by approved scope and revision before truncation. Keep the best chunk per document per channel, then take max(20, 4 × limit) documents per channel.
2. Stream vectors in the current space, checking dimension, finite values and nonzero norm. Sort by descending cosine similarity and load bodies only for final excerpts. Evaluate exact scans first, then compare sqlite-vec and other indexes if latency becomes unacceptable.
3. Sum `1/(60+rank)` per document, starting ranks at 1 and contributing zero for absence. Break ties by keyword rank and ID. Preserve BM25 order for keyword-only queries. Expose channel ranks, winning chunks and fallback reasons via `--explain`.
4. Rerank authorized representatives from the top 20 and refill only their original slots. Keep fusion order on incomplete, duplicate or invalid indices or timeouts. Query embedding failure falls back to keywords. Reranking failure preserves previous results.

## Remote requests and privacy

Local and masked full-text indexes use `docs` and `agent_docs`. Approval receipts always verify original Markdown. Scan reports record revisions, rule versions, fields, types and positions. A failed draft write rolls back its scan record. Reads recompute masking before truncation or chunking. Relationships use verified metadata. See [automatic masking](remote.en.md#automatic-masking).

```yaml
remote:
  enabled: false
  base_url: https://api.moark.com/v1
  api_key_env: MOARK_API_KEY
  embedding: Qwen3-Embedding-4B
  rerank: Qwen3-Reranker-4B
  timeout_seconds: 5
```

- Read trusted HTTPS destinations from user configuration only. Block redirects across destinations. Each request prefers a nonempty environment variable, then a library credential bound to the URL and variable name. Exclude bodies, queries, vectors and credentials from logs. Credentials alone cannot enable networking.
- Have humans preview outbound fields and authorize embedding and reranking separately for the target, model, purpose, scope and revision. Exclude drafts, referenced files and unauthorized metadata. Queries can also be sensitive. `--hybrid` permits embedding this query and `--rerank` separately permits reranking. MCP defaults to local access.
- Recheck grants before sending. On revocation stop new requests, unlink vectors and remove unused cache entries. Previously sent data cannot be recalled. Recheck versions before storing responses. Partition by provider, normalized URL, model and revision, dimensions, preprocessing and chunking version. Hash the exact input. Never mix spaces even at equal dimensions. A cache hit still requires permission.
- Warn on disabled services, missing keys or vectors, timeouts, rate limits and invalid responses. Retry only missing inputs after partial batch failures. Explicit embedding failures should report counts and return nonzero while local search remains usable.
- [Moark documentation](https://moark.com/docs/openapi/v1) returned HTTP 403 during initial research. Verify model IDs, authentication, batch limits, dimensions, rerank path and result indices independently. OpenAI compatibility alone does not define reranking. Test allowed requests and fallback with mock services before using authorized synthetic content for live validation.

## Proposed development and acceptance tests

| Phase | Deliverables and checks |
| --- | --- |
| P0 Toolchain | The original cloud image's /usr/bin/go launched a board game. Install and verify the official toolchain with go version and go env GOROOT. Create, populate, reopen and query FTS5 on macOS and Linux |
| P1 Offline CLI | init, add, review, ls, show, index, search, doctor and JSON. Share across worktrees, isolate clones, drafts and personal notes. Rebuilding SQLite preserves IDs and lines. Test Chinese offline |
| P2 Collaboration | new, edit, rm, TUI, freshness and MCP. Prevent concurrent overwrites and publication after external tampering. Deny approval via MCP. Detect obsolete references |
| P3 Hybrid search | Mock requests verify authorization, revocation, caching, same-dimension model changes, HTTP 429 and timeouts. Compare BM25, RRF and reranking using Recall@10, MRR@10, p95 and outbound volume on labeled Chinese, English, mixed code and paraphrases |

The first milestone imports a Chinese draft from stdin, approves it, retrieves the source in another process and reproduces results after rebuilding. Defer persistent services, cloud sync, automatic conclusions and cross-project graph traversal.
