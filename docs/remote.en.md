# Remote search and privacy

[简体中文](remote.md) | **English**

Remote calls are off by default. Edit the trusted user config.yaml only after reviewing the endpoint. Set the API key in the named environment variable through your secret manager. Never put the value in the library.

```yaml
version: 1
limit: 10
budget: 1500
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
dk authorize ID embed
dk authorize ID rerank
dk index --embed
dk search "SQLite" --hybrid --rerank --json
dk authorize ID embed --revoke
dk authorize ID rerank --revoke
```

- `index --embed` sends authorized Markdown body chunks, including code and any secrets in the body. The local cache uses the provider URL, model ID, chunker version, scope, note ID, revision and chunk digest. Use a new model ID for incompatible model changes. Incompatible vector dimensions are skipped. Per-note grants require renewal after note or model changes. Restore does not restore grants.
- `search --hybrid` allows sending this query to the embedding endpoint. `--rerank` also permits sending the query and eligible excerpts to the reranker. Default CLI search, context, TUI and MCP use local retrieval. Revocation cannot retract prior requests. Protect backups of SQLite and grants.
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
dk authorize ID embed -space web --revoke
dk authorize -space web --embed --revoke
```

- Type `authorize` to grant access. Only `import --embed` schedules automatic processing. Ordinary review stays offline. A request is bound to the draft revision and grant generation. Editing the draft or revoking and granting again invalidates the old request. Resync with `--embed` or run `dk index -space web --embed` after publication.
- Type `revoke` for individual exclusions. They override the space grant across revisions. A restored note needs a fresh individual grant to rejoin embedding.
- Revoking a space clears its cached vectors across models, preserving independent note grants. Sent requests cannot be retracted. Library backups contain grants. Check them after restore.
