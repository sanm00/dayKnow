# Performance and retrieval evaluation

[简体中文](evaluation.md) | **English**

Run from the repository root. Temporary libraries and a simulated provider require no API key.

```sh
./scripts/evaluate.sh quality
./scripts/evaluate.sh scale
./scripts/evaluate.sh all
```

## Short-note scale test

Linux, Go 1.26.12, direct Go store calls. Each size uses a fresh space. The test imports synthetic Markdown sequentially, approves each note, syncs unchanged files and rebuilds the full-text index. Keyword P95 covers 100 in-process queries like `写锁 topic1`. Input generation, startup and cleanup are excluded. These single-run timings may differ for long notes, multiple chunks and other storage.

| Notes | Import | Publish | Unchanged sync | Rebuild | Keyword P95 |
|---:|---:|---:|---:|---:|---:|
|100|86 ms|197 ms|5 ms|9 ms|0.89 ms|
|1,000|1.04 s|2.41 s|56 ms|97 ms|1.86 ms|
|10,000|9.27 s|24.68 s|544 ms|889 ms|6.30 ms|

## Retrieval quality

The [fixture](../internal/store/testdata/retrieval.tsv) has 12 Chinese and 12 English queries, each with one target. Three passes give 72 samples per mode. Recall@10 measures top-ten hits. MRR@10 averages reciprocal ranks with zero for misses.

| Mode | Recall@10 | MRR@10 | P95 |
|---|---:|---:|---:|
| FTS5 / BM25 | 0.7083 | 0.6667 | 1.44 ms |
| Vector | 1.0000 | 0.8472 | 8.71 ms |
| RRF | 1.0000 | 0.9583 | 10.09 ms |
| RRF + Rerank | 1.0000 | 0.8681 | 10.24 ms |

Full-text search, cosine similarity and RRF use project code. A bilingual dictionary simulates vectors and the ranker uses similarity and word overlap. RRF ranked best here. This offline regression test cannot predict Moark quality, cost or network latency. CI checks Recall/MRR floors of 0.60/0.60 for keywords, 0.95/0.80 for vectors and reranking, and 0.95/0.90 for hybrid.

The offline 120-query regression test requires Recall@10 ≥ 0.60, MRR@10 ≥ 0.50 and Top 1 ≥ 0.45. See the [measured results](baseline.en.md).

## Local heading ranking at scale

Run `./scripts/evaluate.sh scale` for 100 queries at each size. The table reports one Linux run on short generated notes using Go store calls. It excludes process startup and network time. The last column measures a single absent English word. A typo miss scans indexed titles and verifies plausible candidates against published Markdown.

| N | BM25 P95 (ms) | Guided P95 (ms) | Miss (ms) |
|---:|---:|---:|---:|
| 100 | 0.37 | 0.53 | 0.38 |
| 1,000 | 0.88 | 1.12 | 2.06 |
| 10,000 | 3.45 | 5.09 | 26.45 |
