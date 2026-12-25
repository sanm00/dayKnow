# Cross-provider and real-library evaluation

[简体中文](benchmark.md) | **English**

Run from the DayKnow source root with Go 1.25+. The first run may fetch Go dependencies. JSON goes to stdout and diagnostics to stderr. Keep queries and reports outside the repository.

## Cross-provider retrieval baseline

Run from the source root with Go 1.25+. The default uses a temporary library and [24 fixed bilingual cases](../internal/store/testdata/retrieval.tsv) without calling a model. At K=10, FTS5 / BM25 retrieves 17/24 targets in the top ten (Recall@10 0.7083, MRR@10 0.6667).

```sh
./scripts/benchmark.sh --k 10
cp scripts/providers.example.yaml "$HOME/dayknow-providers.yaml"
```

Edit your local copy of the [template](../scripts/providers.example.yaml), replace the HTTPS URL and models for `other`, and set each key via its environment variable. Use only trusted profiles. The following command sends synthetic text and queries to both services and may incur charges. Omit `--rerank` to compare embedding providers alone.

```sh
./scripts/benchmark.sh --providers "$HOME/dayknow-providers.yaml" \
  --provider moark,other --k 10 --live --rerank > "$HOME/dayknow-results.json"
```

Check `Comparable` before comparing vector, RRF hybrid and reranked results. The script checks cases, parameters, keyword ranks and authorized coverage, and flags fallback.

Give each provider/model combination its own name. Services must support HTTPS Bearer authentication and OpenAI-compatible `/embeddings`. Optional `/rerank` must return `results[].index` and `relevance_score`. Use environment variable names only for `api_key_env`. If one provider needs scalar input, set `--batch-size 1` for all. The default is 8 chunks.

Profiles run sequentially with stable fixture IDs and separate temporary indexes. `Baseline` identifies documents, labels, K and options. `Coverage` identifies usable chunks and rerank permissions. `Providers` holds each profile report. `Comparable` requires two or more successful runs with matching fingerprints and keyword ranks. Network conditions, tokenization and pricing can still differ.

For real libraries append `--providers FILE --provider NAME` to the live command below. Each endpoint/model needs its own grants and cached vectors. Switching models may replace note or space grants. Prepare and run each profile separately if necessary, checking fingerprints, keyword ranks and degradation before comparing reports. Profile overrides apply only to this process.

`--extended` adds 96 bilingual paraphrases. Local top-ten hits reach 78/120. `--reuse-query` requires `--live`. Modes share successful embeddings for identical queries, endpoints and models in memory until exit. For 120 questions with reranking, expect 245 requests instead of 485, or 242 instead of 482 with cached documents. Timings include cache hits. Disable reuse for latency comparisons.

## Try synthetic data first

```sh
./scripts/benchmark.sh
# Set MOARK_API_KEY securely on your machine before the next command
./scripts/benchmark.sh --live --rerank > /tmp/dayknow-sample.json
```

The default runs keyword search only. Synthetic runs publish [24 fixture notes](../internal/store/testdata/retrieval.tsv) in a disposable library. Inspect the fixture first. Without a profile file, `--live` permits fixed probes, synthetic texts and queries to https://api.moark.com/v1 using Qwen3-Embedding-4B and Qwen3-Reranker-4B. `--rerank` also permits authorized candidate snippets. A full run normally makes 101 potentially billable requests. Use `dk doctor --remote` for connectivity alone.

## Evaluate real notes

Check published notes and vector coverage in one space. See [configuration and grants](remote.en.md). Reuse the existing index. If needed, separately run `dk index -space web --embed` to send eligible chunks for indexing.

```sh
dk ls -space web --json
dk stats -space web --json
```

Create a UTF-8 TSV with a tab between `query` and `ids`. Replace these sample questions and placeholders with real queries and complete published IDs. Separate multiple relevant IDs with commas. Start with 3–5 questions covering exact terms, paraphrases and cross-language queries.

```sh
printf 'query\tids\nHow do I restore the database?\tID_A,ID_B\nSQLite locks\tID_C\n' > "$HOME/dayknow-cases.tsv"
./scripts/benchmark.sh --space web --cases "$HOME/dayknow-cases.tsv" --k 5
./scripts/benchmark.sh --space web --cases "$HOME/dayknow-cases.tsv" --k 5 --live --rerank > "$HOME/dayknow-result.json"
```

Replace `--space web` with `--default` for default notes. Home precedence is `--home`, `DAYKNOW_HOME`, then `~/.dayknow`. The script validates labels first and never approves, grants access to or embeds real notes. With a real library, `--live` uses existing Moark settings and cached vectors, probes embedding and, with `--rerank`, reranking with fixed text and sends queries for embedding. Only adding `--rerank` sends queries and authorized snippets for reranking. Candidates can include unlabeled notes from the selected source. Fewer than two eligible candidates causes fallback. Check that queries may leave the device. Budget up to four requests per question plus two probes.

## Retain synthetic libraries and compare reports

Temporary data is removed by default. `--keep` creates an isolated library under `.benchmark/`. `--data-dir DIR` selects a parent directory. `--reuse` requires matching fixtures, models and remote modes. Do not add notes manually. These options exclude real libraries. Live query and rerank calls still run.

```sh
./scripts/benchmark.sh --keep --output benchmark.json
./scripts/benchmark.sh --reuse --compare benchmark.json --output benchmark-next.md
```

`--output` creates a new file and keeps JSON on stdout. Single runs support Markdown and `--compare` against a successful JSON baseline with matching cases, K, modes and coverage. `Delta` is current minus previous. Top1/3/5 measure hit rate within min(K,N). Mean and P50/P95/P99 are in ms. `Usage.Endpoints` counts requests, cumulative time, failures, usage fields and explicit zeros per endpoint. Preference is `total_tokens` / `totalTokens`, then `input_tokens` / `inputTokens` or `prompt_tokens` / `promptTokens` (input only). Missing, unknown and invalid fields are counted separately. Missing or zero counts do not imply free usage.

## Interpret results

- `Passed` requires no degradation and at least one hit per requested mode. Failures exit nonzero. This is a functional minimum. Compare quality on the same labels.
- `Recall` averages the fraction of relevant IDs retrieved in the top K per query. `MRR` averages reciprocal first-hit ranks. `P95ms` includes network latency. K defaults to 10.
- `Ranks` follows query order with 0 for misses and -1 for degradation. Metrics use `Valid` samples only. Check `Degraded` and `Warnings` before comparisons. For `vector_unavailable` check cache, grants and network. For `insufficient_rerank_grants` check candidate permissions. Avoid comparing different valid subsets.
- `Usage` counts requests and recognized provider usage. Counts are partial when `ResponsesWithUsage` is below `Requests`. `Batch` is a subset for synthetic indexing. Avoid double counting and check billing with the provider. Reports omit keys, notes and query text.

## Query cache and usage diagnostics

Use `--keep` on the first run and `--reuse` on subsequent runs. This sends synthetic content and may incur charges.

```sh
./scripts/benchmark.sh --extended --live --rerank --keep --reuse-query
```

Per mode, `QueryRequests` counts query embedding calls, `QueryCacheHits` counts hits and `QueryNetworkMs` sums call duration in milliseconds. `--compare` requires matching `ReuseQuery`. In `Usage.Endpoints`, `UsageFields` counts types by field path, including `integer_zero`, `integer` and `decimal`, without field values. Zero or unknown usage does not imply free service.

## Local labels and regression checks

Generate local labels from current published titles and IDs in one space or the default library. The sensitive TSV is created with mode `0600` and never overwrites a file. Rewrite titles into realistic questions and verify expected IDs before benchmarking. Title matches can inflate scores.

```sh
./scripts/benchmark.sh --space dayknow --generate-cases "$HOME/dayknow-cases.tsv"
```

Generation allows only `--home` and one source (`--space` or `--default`). It makes no model calls. After reviewing the labels, run the following.

```sh
./scripts/benchmark.sh --space dayknow --cases "$HOME/dayknow-cases.tsv" --output "$HOME/base.json"
./scripts/benchmark.sh --space dayknow --cases "$HOME/dayknow-cases.tsv" --compare "$HOME/base.json" --check-regression --max-p95-increase 25 --output "$HOME/check.md"
```

Alone, `--compare` reports differences. `Delta.Improved` and `Delta.Worse` list one-based question numbers by first relevant rank, with misses last. `--check-regression` fails on any decline in Recall, MRR or Top1 in any mode. `--max-p95-increase 25` allows up to 25% P95 growth and fails if the old P95 is zero. Either check can run independently. Failures preserve the report, set `Passed=false` and exit nonzero. Latency checks are off by default because network and short-query timings vary.

### Compare local search modes

The benchmark runs both `keyword` (BM25 baseline) and `guided` (local CLI ranking). Use `--docs` offline for the bilingual manuals. The command uses temporary storage and rejects live calls. With `--compare` and JSON output it also creates a Markdown report. Use fresh filenames. Quality checks cover Recall, MRR and Top1. Add `--max-p95-increase 25` to limit latency regression to 25%. Historical reports without Guided compare shared modes only. Changing manual content changes the baseline.

```sh
./scripts/benchmark.sh --docs --k 5 --output manuals.json
./scripts/benchmark.sh --docs --k 5 --compare manuals.json --check-regression --output manuals-next.json
```

## Document and routing checks

The [manifest](../scripts/benchmark/testdata/documents.txt) contains 28 Markdown files. Guided and Smart share [development and acceptance queries](../scripts/benchmark/testdata/documents.tsv) and a separate [verification set](../scripts/benchmark/testdata/verification.tsv). Use `dev` (66), `accept` (100) or `verify` (50). Guided is the default. These suites reject remote flags and use temporary libraries.

```sh
./scripts/benchmark.sh --documents dev --output guided-dev.json
./scripts/benchmark.sh --documents accept --mode smart --output smart-accept.json
./scripts/benchmark.sh --documents verify --mode smart --output smart-verify.json
./scripts/benchmark.sh --routing --output routing.json
```

Use new filenames. `--routing` combines the Smart acceptance set with 120 synthetic queries across six modes using a simulated model. Request counts do not measure real billing. See the [baseline and thresholds](../reports/README.md). The aliases `--v7`, `--v9` and `--v10` select `--synthetic`, `--documents` and `--routing`. Reports keep dataset versions for comparison.

CI also checks 17 Markdown files from the pinned Cobra dependency. The original and unique-section sets each contain 20 positive and 6 negative queries. Both must pass all Smart thresholds independently. The original set retains first-occurrence matching for repeated markers. Section@10 checks actual excerpts within the top ten, including linked examples. Each target counts once.

CI exports ten offline JSON reports per platform for 14 days. To reproduce them, run `DK_COBRA_DOCS="$(go list -m -f '{{.Dir}}' github.com/spf13/cobra)" DK_BENCHMARK_DIR="$PWD/.benchmark/run-1" go test -count=1 ./scripts/benchmark` with a fresh output directory. Only the separate **Live synthetic benchmark** workflow sends fixed samples to Moark. Run it manually on main with the `MOARK_API_KEY` secret and confirm possible charges. It never reads a personal library.

## Synthetic

Run at the repository root. The temporary suite rejects real libraries, remote calls and retained directories. Choose 100 (default), 1000 or 10000 notes. The largest run creates tens of thousands of temporary files and can take several minutes.

```sh
./scripts/benchmark.sh --synthetic --size 100 --output benchmark-base.json
./scripts/benchmark.sh --synthetic --size 100 --compare benchmark-base.json --check-regression --output benchmark-next.json
```

- The first 120 queries come from the extended set. Each [synthetic.tsv](../scripts/benchmark/testdata/synthetic.tsv) row adds a same-language query, a cross-language query, an identifier and a variant, in that order. There are 72 fixed targets plus operational, configuration and code distractors. Each positive query has one target. Found counts top K hits and First counts top 1 hits.
- Any result for one of the 24 [negative queries](../scripts/benchmark/synthetic.go) counts as a false positive. V7.Missed and V7.FalsePositives use separate one-based case numbers. A higher false positive rate fails the quality check. Use the same size, queries and K for comparison.
- Latency and allocation metrics cover the 312 positive queries. AllocBytesPerQuery uses the Go runtime total allocation delta. Peak memory may differ. RebuildMS measures only the FTS rebuild. The suite makes no model requests.
- CI runs `TestSyntheticRegression` in the normal Go tests. With 100 notes and K=10, Guided requires Recall ≥ 0.95, MRR ≥ 0.90, Top1 ≥ 0.85 and a false positive rate ≤ 0.125. These synthetic regression checks do not predict quality on private libraries.

## Privacy acceptance

Run `make check-privacy` with temporary libraries, synthetic fixtures and simulated model responses. No API key is needed. Regular CI also covers the suite through Go tests and the MCP smoke test.

The [shared dataset](../internal/privacy/testdata/acceptance.json) contains 21 positive and 7 negative examples. Every example has an exact expected output. Positive examples also specify a type. All cases must pass. False positives, misses, residual values, incorrect offsets and lost expected context fail the suite. Go checks Unicode code point ranges and actual embedding and reranking request text. MCP processes verify receipts, hub and fixed reads, and citations.

Regression tests also cover chunk boundaries, truncation, local-only queries, protected tags and revocation, space aliases, stale revisions, false relations, draft conflicts and mixed-version index repair. Live Codex sessions and provider billing reconciliation are separate checks.
