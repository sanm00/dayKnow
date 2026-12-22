# Moark measured baseline

[简体中文](baseline.md)

Two user-supplied development runs predate the keyword changes below. Both used 24 short synthetic notes, K=10, Qwen3-Embedding-4B (1024 dimensions) and Qwen3-Reranker-4B. No mode degraded. The extended set adds 96 bilingual paraphrases to the original 24 questions.

## 24 questions

| Mode | Recall@10 | MRR@10 | Top 1 | Top 3 | Top 5 | P95 ms |
|---|---:|---:|---:|---:|---:|---:|
| BM25 | 0.6250 | 0.6250 | 15/24 | 15/24 | 15/24 | 0.27 |
| Vector | 1.0000 | 0.8764 | 19/24 | 23/24 | 24/24 | 540.45 |
| RRF | 1.0000 | 0.9250 | 21/24 | 23/24 | 24/24 | 483.75 |
| RRF + Rerank | 1.0000 | 0.9097 | 20/24 | 24/24 | 24/24 | 856.18 |

## 120 questions

| Mode | Recall@10 | MRR@10 | Top 1 | Top 3 | Top 5 | P95 ms |
|---|---:|---:|---:|---:|---:|---:|
| BM25 | 0.1333 | 0.1333 | 16/120 | 16/120 | 16/120 | 0.20 |
| Vector | 1.0000 | 0.9100 | 100/120 | 119/120 | 120/120 | 482.21 |
| RRF | 1.0000 | 0.9197 | 102/120 | 119/120 | 120/120 | 516.77 |
| RRF + Rerank | 1.0000 | 0.9681 | 113/120 | 120/120 | 120/120 | 872.25 |

Reranking lost one first-place hit on the original 24 but improved from 81 to 93 on the 96 paraphrases. Across all 120, 16 ranks improved, 4 declined and 100 stayed flat. Consider reranking for paraphrases at a P95 cost of about 355 ms. Evaluate real libraries independently.

The runs made 101 and 482 requests respectively. The second reused 24 document vectors. All 437 embedding responses reported `total_tokens=0` and 146 rerank responses lacked recognized counts. Costs remain unknown.

## Offline retest after the change

On a strict miss, remove common question words, try all remaining terms, then allow partial matches. Relaxed results apply to local search and fallback when vector results are absent. Original top-ten hits rose from 15 to 17 with MRR 0.6667. Extended hits rose from 16 to 78 with 60 first-place hits, Recall@10 0.6500 and MRR@10 0.5701. All previous hits remained. Partial matches can introduce noise, so verify citations.

Live commands in the [benchmark guide](benchmark.en.md) send data and may incur charges. These offline checks require no key.

```sh
./scripts/benchmark.sh
./scripts/benchmark.sh --extended
```

## v3 live run with query reuse, 120 questions

Same baseline, authorization coverage and models. All 24 document chunks were cached. No mode degraded.

| Mode | Recall@10 | MRR@10 | Top 1 | Top 3 | P95 ms |
|---|---:|---:|---:|---:|---:|
| keyword | 0.6500 | 0.5701 | 60/120 | 77/120 | 0.67 |
| vector | 1.0000 | 0.9100 | 100/120 | 119/120 | 458.93 |
| hybrid | 1.0000 | 0.9197 | 102/120 | 119/120 | 12.98 |
| reranked | 1.0000 | 0.9639 | 112/120 | 120/120 | 425.54 |

Against the previous 120 questions, keyword gained 62 hits. Vector and hybrid ranks were identical. Only reranked case 92 fell from first to second. Reranking gained ten first-place hits over hybrid in v3.

Requests fell from 482 to 242. Vector computed 120 query embeddings. Hybrid and reranking reused all 120 each. Their P95 excludes query embedding network time and cannot predict standalone latency.

All 121 embedding calls reported `total_tokens` of zero. All 121 rerank responses included integer `totalTokens` and `promptTokens`. v3 retained field types and frequencies only. Actual counts cannot be recovered. The parser now handles both naming conventions. Consult provider billing for costs.

## Moark v5

120 synthetic questions, 24 notes, K=10, Qwen3-Embedding-4B (1024 dimensions), Qwen3-Reranker-4B. All target ranks match v4. Rebuilding 24 chunks added three calls (245 total). The reranker reported 211,278 tokens. All 124 embedding responses reported zero, which does not establish cost. Hybrid and reranked results reused all query vectors. Guided was introduced after v5.

| Mode | Recall@10 | MRR@10 | Top1 | P95 ms |
|---|---:|---:|---:|---:|
| keyword | 0.65 | 0.5701 | 0.5000 | 0.85 |
| vector | 1 | 0.9100 | 0.8333 | 574.60 |
| hybrid | 1 | 0.9197 | 0.8500 | 11.16 |
| reranked | 1 | 0.9639 | 0.9333 | 453.16 |
