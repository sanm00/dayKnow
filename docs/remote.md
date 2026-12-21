# 远程检索与隐私

**简体中文** | [English](remote.en.md)

远程调用默认关闭。核对服务地址后再编辑用户目录下的 config.yaml。请通过密钥管理器设置指定的环境变量，切勿将密钥值写入知识库或版本库。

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

将 enabled 设为 true 启用。普通发布不授权外发。把 ID 替换成已发布笔记的标识符，逐篇核对正文、用途、目标和模型，再输入 authorize。融合排名前 20 的候选中至少两篇需获重排授权。查询本身也可能包含敏感信息。

```sh
dk authorize ID embed
dk authorize ID rerank
dk index --embed
dk search "SQLite" --hybrid --rerank --json
dk authorize ID embed --revoke
dk authorize ID rerank --revoke
```

- `index --embed` 将已授权的 Markdown 正文分块发送到服务端，其中可能包含代码和敏感信息。缓存按服务地址、模型 ID、分块器版本、范围、笔记 ID、修订版本和分块摘要区分。模型出现不兼容变更时请换用新模型 ID。检索会跳过维度不兼容的向量。笔记或模型变化后需重新授权。从回收站恢复不会恢复授权。
- `search --hybrid` 允许外发本次查询以生成向量。`--rerank` 还允许将查询和获授权片段发给重排服务。默认 CLI 搜索、context、TUI 和 MCP 仅使用本地检索。撤销无法收回已发送的数据。请保护 SQLite 和 grants 的备份。
- 使用 HTTPS POST /embeddings 发送 model、input，读取 data[0].embedding。POST /rerank 发送 model、query、documents 和 top_n，读取 results 中的 index、relevance_score。客户端不跟随重定向。协议已通过模拟响应测试，尚未验证 Moark 真实端点和模型可用性。
- 向量服务失败或缺少可用授权时返回关键词结果和 `vector_unavailable`。重排失败时保留 RRF 顺序并返回 `rerank_unavailable`。授权候选不足时返回 `insufficient_rerank_grants`。撤销两种用途需分别运行上述两条撤销命令，并按提示输入 revoke。
