# Source review and reuse decisions

[简体中文](research.md) | **English**

This static review covers the revisions linked below. We did not run upstream models, services or benchmarks.

## Retrieval in QMD-Go

| Source | Observed behavior | Implication for DayKnow |
| --- | --- | --- |
| [query.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/cmd/qmd/query.go#L26-L128) | Retrieve max(4 × limit, 20) per channel, keywords first. When the vector table exists, try embedding the query. Fall back to keywords on failure. Add 1/(60 + rank) by virtual path without reranking | Use candidate expansion and RRF. Report fallback reasons. Deduplicate within each channel so multiple chunks cannot boost one document repeatedly |
| [search.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/internal/store/search.go#L21-L66) and [store.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/internal/store/store.go#L148-L164) | Retain ASCII letters, digits and apostrophes and combine prefix terms with AND. FTS column order is filepath, title, body, so the 10× BM25 weight applies to the path | Chinese-only queries become empty. Mixed queries can lose Chinese terms. Build our own query encoder and weight title, tags and body explicitly |
| [chunk.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/internal/store/chunk.go#L3-L63) | Default length 3200 and overlap 480. Search for boundaries near the end and slice Go strings by byte | Long Chinese runs can split a UTF-8 sequence. Prefer Markdown boundaries and record source lines |
| [embedding.go](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/internal/store/embedding.go#L132-L205) | Load all active chunks and bodies, compare cosine similarity per row and sort with nested loops. No collection or model filter. Vector metadata uses only hash and seq as its key | A scoped FTS query can still receive vector hits from another collection. Filter both channels early, include model revision in the space identifier and avoid loading full documents during scanning |

[go.mod](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/go.mod) uses Go 1.25, go-sqlite3, Cobra, the MCP Go SDK and a locally replaced llama.cpp binding. Core search lives under internal and fusion is tied to the command layer. Evaluate Cobra and the official MCP Go SDK independently. Implement retrieval without importing QMD-Go or its local model build. The [README](https://github.com/ba0f3/qmd-go/blob/6a9162ff46a3a675277a3546f7e9889cdd5a4f77/README.md#L449) declares MIT, but we found no standalone LICENSE. Verify copyright and full terms before copying code.

## Comparison with upstream QMD

[Chunking](https://github.com/tobi/qmd/blob/efce8a2f0e4a4e0a7de00757e1dd4c786691d779/src/store.ts#L279-L488) recognizes fenced code and candidate breakpoints. [Hybrid search](https://github.com/tobi/qmd/blob/efce8a2f0e4a4e0a7de00757e1dd4c786691d779/src/store.ts#L6957-L7238) probes filtered BM25 for strong hits before optional expansion, batch embedding, fusion and reranking. The [fusion function](https://github.com/tobi/qmd/blob/efce8a2f0e4a4e0a7de00757e1dd4c786691d779/src/store.ts#L6063-L6105) awards top-rank bonuses and subsequent blending varies with rank. Preserve intermediate ranks and evidence. Start with equal weights and no generative expansion. Measure locally before adding bonuses. The [MIT license](https://github.com/tobi/qmd/blob/efce8a2f0e4a4e0a7de00757e1dd4c786691d779/LICENSE) permits reuse subject to its terms, but this design requires no TypeScript runtime.

## Knowledge organization in Basic Memory

- The [parser](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/markdown/entity_parser.py#L178-L232) extracts observations and relations from Markdown tokens. It retains the original link paths for later resolution. DayKnow reviews whole notes, preserving original content and explicit references without separate lifecycles for observations.
- [Write preparation](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/services/entity_service.py#L306-L346) centralizes permalink and conflict handling. [Move detection](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/index/local_moves.py#L272-L310) pairs creation and deletion events using checksums. Stable IDs in managed Markdown allow simultaneous renaming and editing without merging identical copies.
- The [context tool](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/mcp/tools/context.py#L217-L258) reads neighboring notes by identifier and depth. Start with one-hop references and backlinks in details. Check each target's visibility to avoid fetching private content.
- [Script-aware indexing](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/src/basic_memory/repository/script_ngrams.py#L168-L187) builds portable text from unigrams and consecutive bigrams. The experiment below tests the bigram idea.
- The [project metadata](https://github.com/basicmachines-co/basic-memory/blob/5329c73be9bd54bd6366074d5d7a1752ad1ecab6/pyproject.toml) declares AGPL-3.0-or-later. Use design insights only. Write Go logic and tests independently without porting code or embedding a Python service.

## Reproducible Chinese FTS5 experiment

This small experiment used SQLite 3.53.1 through Python. It measures contiguous substring recall only. It does not establish semantic quality or Go driver performance.

```python
import sqlite3
db = sqlite3.connect(":memory:")
db.execute("CREATE VIRTUAL TABLE f USING fts5(raw, grams)")
for t in ["跨会话长期记忆共享", "长期任务与短期记忆", "长期记忆", "记忆长期"]:
    db.execute("INSERT INTO f VALUES (?,?)",
               (t, " ".join(t[i:i+2] for i in range(len(t)-1))))
def hits(expr):
    return {r[0] for r in db.execute("SELECT raw FROM f WHERE f MATCH ?", (expr,))}
assert hits("raw:长期记忆") == {"长期记忆"}
assert hits('grams:"长期 期记 记忆"') == {"长期记忆", "跨会话长期记忆共享"}
```

The default tokenizer finds only the standalone phrase. Ordered bigrams also match the phrase inside a longer sentence while excluding reversed and interrupted cases. Further tests should cover single characters, punctuation, English identifiers, cross-chunk matches and index size.
