# Remote search and privacy

[简体中文](remote.md) | **English**

Remote calls are off by default. Check the endpoint before editing your trusted `config.yaml`.

DayKnow checks the named environment variable first, then the [local credential file](cli.en.md#dk-auth) if the variable is empty. Keep secrets out of notes, YAML and version control.

```yaml
remote:
  enabled: false
  base_url: https://api.moark.com/v1
  api_key_env: MOARK_API_KEY
  embedding: Qwen3-Embedding-4B
  rerank: Qwen3-Reranker-4B
  timeout_seconds: 5
```

Set enabled to true to opt in. Replace ID with an approved note's identifier. Check the displayed content, purpose, target and model, then type authorize. Repeat for each note. Reranking requires at least two eligible candidates among the top 20 fused results. Approval alone grants no permission. The query itself may contain sensitive information.

```sh
dk authorize ID --default --embed
dk authorize ID --default --rerank
dk index --embed
dk search "SQLite" --default --rerank --json
dk authorize ID --default --embed --revoke
dk authorize ID --default --rerank --revoke
```

- `index --embed` sends authorized Markdown body chunks, after masking detected values. Undetected secrets can still be sent. The local cache uses the provider URL, model ID, chunker version, scope, note ID, revision and chunk digest. Use a new model ID for incompatible model changes. Incompatible vector dimensions are skipped. Per-note grants require renewal after note or model changes. In older versions, Restore does not restore grants. Unarchiving also requires new grants.
- `search --hybrid` allows sending this query to the embedding endpoint. `--rerank` also permits sending the query and eligible excerpts to the reranker. The CLI follows `search.mode`, initially `smart`. Context, TUI and MCP remain local by default. Revocation cannot retract prior requests. Protect backups of SQLite and grants.
- The protocol uses HTTPS POST /embeddings with model and input, expecting data[0].embedding. POST /rerank takes model, query, documents and top_n, expecting results with index and relevance_score. No redirects are followed. Version 1.2.0 verified the Moark models above with fixed test strings. Actual charges remain unverified.
- Vector failure or missing permissions yield keyword results and vector_unavailable. Reranker failures preserve RRF order and report rerank_unavailable. Insufficient grants produce insufficient_rerank_grants. Revoke both purposes independently by typing revoke at each prompt.

## Space grants and automatic embedding

Use a space grant only when all content in that space may leave the device. It binds the endpoint, model, chunker and space identity and includes current and future published bodies, including original front matter and code. Renaming retains the grant. Global, personal, other spaces and reranking remain outside it. Only a human in a terminal can grant access. SDK, MCP and JSON mode cannot.

```sh
dk authorize -space web --embed
dk import ./docs -space web --sync --embed
dk review -space web --batch
dk stats -space web
dk import -space web --sync --embed
dk authorize ID -space web --embed --revoke
dk authorize -space web --embed --revoke
```

**Upgrade notice**  The new default is `index.embedding.mode=smart`. With remote access and existing space embedding grants, future publications may send content and incur charges. To keep manual indexing, run `dk config index.embedding.mode manual` after upgrading and before writing or syncing.

Publication updates the local SQLite FTS5 index immediately. Automatic embedding processes newly published revisions from CLI, SDK, MCP, human review, import and sync only when remote access and a space embedding grant are active. Only missing chunks are sent. Unchanged chunks reuse vectors for the same note and model. Drafts, excluded notes and notes with protected tags stay local. Eligible notes are masked before chunking.

| Embedding policy | Behavior after publication |
| --- | --- |
| `smart` (default) | Process published notes with `current` freshness after masking. Skip review tags, due dates already reached and uncertain freshness. |
| `auto` | Process all new revisions eligible under grants and sensitive-data protections, including approved review-tagged notes. |
| `manual` | Only process explicit requests such as `dk index --embed` and `dk import --embed`. |

`index.embedding.async=true` queues work inside the process. MCP can return a publication receipt early. The CLI and SDK wait for completion on normal close. Set it to `false` to wait during submission. Transient errors allow `index.embedding.retry` extra attempts, default 3, range 0 to 5. Failures leave the publication intact. After an interrupted process use `dk index -space web --embed` to resume. Charges may apply.

- Explicit `import --embed` uses its own path. Published matches run immediately. Draft requests bind to a revision and grant generation and run once on publication.
- For untrusted sources set both `review.mode` and `index.embedding.mode` to `manual` and omit `--embed`.
- Type `revoke` for individual exclusions. They override the space grant across revisions. A restored note needs a fresh individual grant to rejoin embedding.
- Revoking a space clears its cached vectors across models, preserving independent note grants. Sent requests cannot be retracted. Library backups contain grants. Check them after restore.

## Connectivity and batches

The default check stays local. With remote access enabled and the key set, `dk doctor --remote --json` calls Embedding and Rerank with fixed test strings. Charges may apply. No notes are sent. Success returns `local`, `embedding`, `dimensions` and `rerank`.

```sh
dk doctor --remote --json
dk index -space web --embed --workers 2 --batch-size 8 --rate 4 --retry=2 --json
```

Only `index --embed` accepts these options. The example uses the defaults. `--workers` sets concurrency (1–16), `--batch-size` sets chunks per request (1–64), `--rate` caps requests per second across workers including retries (1–100), and `--retry=N` allows 0–5 extra attempts per batch. Use `--batch-size 1` for scalar-only services.

Batches use an array of strings and match responses by `data[].index`. Temporary errors such as HTTP 429, 408 or 5xx trigger exponential backoff starting at 250 ms. Retry-After is honored. Delays above 30 seconds stop the run. Grants are checked again before retries.

Live terminal progress goes to stderr. JSON `data` includes eligible `total_chunks`, existing `cached_chunks`, ready `embedded_chunks` including cache hits, unfinished `failed_chunks` including unsent chunks, `requests`, `retries` and `reported_tokens` (zero if omitted). Batch failures retain partial progress. Fix the issue and repeat the command to reuse committed batches.


## Space reranking grants

Inspect `dk authorize -space web` first. Run `dk authorize -space web --rerank` only if current and future published candidate excerpts may be sent. Note exclusions take priority. Adding `--revoke` removes the space rerank permission only, preserving individual grants and cached vectors. The default candidate count is 20. Set `--rerank-candidates N` to adjust it.

## Local-only notes

Use `--tags sensitive` to keep a note out of remote embedding and reranking, even with a grant. Local searches still find it. Queries with detected sensitive values stay local. Remote requests for authorized notes use masked content. Detection can miss sensitive material. Use `--keyword` for a confidential query.

Protected tags include `sensitive`, `private`, `secret`, `confidential`, `local-only`, `敏感`, `隐私`, `私人`, `私密`, `机密` and `仅本地`. Matching ignores case and an optional leading `#`. A search filtered by a protected tag or including personal storage stays local. Other searches can still send the query and eligible excerpts from unprotected notes. Detection covers common credential assignments, private key headers, email addresses and some phone and ID formats. Previously sent data cannot be recalled.

## Automatic reranking and query cache

`--smart` tries local search first. When local evidence is weak or the query asks for a comparison, it can send the original query for embedding if `remote.enabled` is true and authorized vectors are available. Reranking requires separate grants for at least two excerpts and is skipped when the leaders agree. Searches that include personal notes, quoted literals and detected sensitive queries stay local. Use `--keyword` to force a local search.

`--auto` permits sending the query for embedding when authorized document vectors exist. It skips reranking when lexical and vector leaders agree or fewer than two candidates have rerank grants. Otherwise the query and granted excerpts may leave the device. Check `mode` and `warnings` for fallback. `dk search` follows `search.mode`.

`--cache` is opt-in with vector, hybrid, rerank, auto or smart searches. It stores a query digest and vector in index.sqlite, isolated by endpoint, model, dimensions and selected spaces. Treat vectors and hashes as sensitive. Entries expire after 24 hours and are pruned on cache use, with a 1,024-entry library limit. Grants are checked on each search. Benchmark query reuse is independent.

```sh
dk search "SQLite" -space web --auto --cache --explain
dk stats --cache
dk stats --usage --embed-price 1 --rerank-price 2
dk cache clear
```

`dk stats --cache` shows active entries and lifetime hit rate since clear. `dk cache clear` removes all query vectors and hit counters across this library, leaving document vectors intact. `--usage` shows mean endpoint latency since timing was introduced. Prices are examples per million tokens in the same currency. Estimates use only positive reported totals across all models at each endpoint type. Null means unpriced or unknown. Verify actual fees with the service.

## Automatic masking

Each write scans the final note locally, including imported and synced Markdown, edits and rollbacks. Rules detect common credential assignments, PEM keys, cookies, URL credentials, email, mainland Chinese mobile numbers, ID patterns, likely card numbers, private IPv4 addresses and some high-entropy values near credential cues. Detection is heuristic. Keep secrets out of the library where possible.

DayKnow stores field names, types and ranges in SQLite by space, note, revision and rule version. It keeps original Markdown, local full-text search and backups intact. This does not encrypt files or restrict shell access. Keep the library and configuration outside the agent's filesystem permissions when isolation is needed.

Agent search uses a separate masked index. The first search after upgrade or rule changes populates it for the selected spaces. A verified read masks the complete fields before extracting excerpts. Stored scan metadata cannot override detection. Existing grants still apply. Previously skipped notes can now contribute masked content to authorized requests. Use a protected tag to exclude the whole note. A rule change invalidates old vector and query cache entries. Check `dk stats --vectors --space web` before running `dk index --embed --space web`, which can incur charges.

Rule version 2 handles spaces and semicolons in assignments, compound Chinese separators, escaped quotes and commented YAML blocks. An unquoted credential can mask a following explanation. Put explanations on separate lines. Complex templates, encoded values and unlabeled short strings may escape detection.

MCP replaces sensitive names with `masked-` followed by 32 lowercase hexadecimal digits. Existing names of that form receive their own aliases. Refresh citations after rule upgrades because selectors can change. During mixed-version use, new agent searches compare document IDs and revisions across both indexes in each selected space and reload only differences from approved Markdown. Upgrade every agent entry point because older processes lack the new masking rules.
