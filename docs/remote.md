# 远程检索与隐私 / Remote search and privacy

默认关闭。仅在信任服务提供商后编辑用户目录下的 config.yaml。密钥通过环境变量提供，不要写入配置文件或版本库。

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

启用时将 enabled 设为 true。逐篇审核实际正文、目标和模型。普通审核不授权远程处理。以下 ID 都需替换，重排至少需要两篇已授权候选。

Set enabled to true to opt in. Replace ID with an approved note's identifier. Check the displayed content, purpose, target and model, then type authorize. Repeat for each note. Reranking requires at least two eligible candidates.

```sh
dk authorize ID embed
dk authorize ID rerank
dk index --embed
dk search "SQLite" --hybrid --rerank --json
dk authorize ID embed --revoke
dk authorize ID rerank --revoke
```

- `index --embed` sends authorized Markdown body chunks, including code and any secrets in the body. The local cache uses the provider URL, model ID, chunker version, scope, note ID, revision and chunk digest. Use a new model ID for incompatible model changes. Incompatible vector dimensions are skipped. Changing notes or models requires a fresh grant. Restore does not restore grants.
- `search --hybrid` allows sending this query to the embedding endpoint. `--rerank` also permits sending the query and eligible excerpts to the reranker. Default CLI search, context, TUI and MCP use local retrieval. Revocation cannot retract prior requests. Protect backups of SQLite and grants.
- The protocol uses HTTPS POST /embeddings with model and input, expecting data[0].embedding. POST /rerank takes model, query, documents and top_n, expecting results with index and relevance_score. No redirects are followed. This protocol was tested with simulated responses. Live Moark endpoint compatibility and model availability remain unverified.
- Vector failure or missing permissions yield keyword results and vector_unavailable. Reranker failures preserve RRF order and report rerank_unavailable. Insufficient grants produce insufficient_rerank_grants. Revoke both purposes independently by typing revoke at each prompt.

注意查询本身也可能包含敏感信息。授权按用途独立管理，撤销不会收回已发送的数据。Moark 的真实端点、模型 ID 与重排协议仍需在有凭据的环境中验证。
