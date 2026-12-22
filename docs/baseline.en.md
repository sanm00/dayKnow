# Moark measured baseline

[简体中文](baseline.md)

One user-supplied development run with 24 synthetic short notes and 24 queries at K=10. Qwen3-Embedding-4B returned 1024 dimensions. Reranking used Qwen3-Reranker-4B. No mode degraded.

```sh
./scripts/benchmark.sh --live --rerank --k 10
```

| Mode | Recall@10 | MRR@10 | Top 1 | Top 3 | Top 5 | P95 ms |
|---|---:|---:|---:|---:|---:|---:|
| BM25 | 0.625 | 0.6250 | 15/24 | 15/24 | 15/24 | 0.34 |
| Vector | 1 | 0.8764 | 19/24 | 23/24 | 24/24 | 634.26 |
| RRF | 1 | 0.9250 | 21/24 | 23/24 | 24/24 | 559.34 |
| RRF + Rerank | 1 | 0.9097 | 20/24 | 24/24 | 24/24 | 843.77 |

Three batches indexed 24 chunks without retries. Of 101 requests, 76 reported zero tokens and the rest lacked usable totals. Cost remains unknown. RRF led in first hits. Reranking improved top-three hits with higher latency. This small sample supports keeping reranking optional. The command sends synthetic data and may incur charges.

## Local results for the extended set

`./scripts/benchmark.sh --extended` adds 96 bilingual paraphrases to the original 24 questions over the same 24 short notes. Keyword retrieval hit 16/120 targets (Recall@10 0.1333), including just 1/96 added questions. FTS5 requires query phrases to match together, making full questions, paraphrases and translated queries difficult. The extended set has no live measurements here. Hybrid results above apply only to the original questions.
