# Remote search and privacy

[简体中文](remote.md) | **English**

Remote calls are off by default. Edit the trusted user config.yaml only after reviewing the endpoint. Set the API key in the named environment variable through your secret manager. Never put the value in the library.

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

- `index --embed` sends authorized Markdown body chunks, including code and any secrets in the body. The local cache uses the provider URL, model ID, chunker version, scope, note ID, revision and chunk digest. Use a new model ID for incompatible model changes. Incompatible vector dimensions are skipped. Per-note grants require renewal after note or model changes. Restore does not restore grants.
- `search --hybrid` allows sending this query to the embedding endpoint. `--rerank` also permits sending the query and eligible excerpts to the reranker. The CLI follows `search.mode`, initially `smart`. Context, TUI and MCP remain local by default. Revocation cannot retract prior requests. Protect backups of SQLite and grants.
- The protocol uses HTTPS POST /embeddings with model and input, expecting data[0].embedding. POST /rerank takes model, query, documents and top_n, expecting results with index and relevance_score. No redirects are followed. This protocol was tested with simulated responses. Live Moark endpoint compatibility and model availability remain unverified.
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

- Type `authorize` to grant access. Only `import --embed` schedules automatic processing. Ordinary review stays offline. A request is bound to the draft revision and grant generation. Editing the draft or revoking and granting again invalidates the old request. Resync with `--embed` or run `dk index -space web --embed` after publication.
- With `import --embed`, authorized auto-published notes may leave the device immediately. For untrusted imports, select `manual` and omit `--embed`.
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

Use `--tags sensitive` to keep a note out of remote embedding and reranking, even with a grant. Local searches still find it. All retrieval modes check queries, note titles and full bodies for likely credentials and personal identifiers. Matching text stays local without redaction. Detection can miss sensitive material. Use `--keyword` for a confidential query.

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
