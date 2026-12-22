# Changelog

[简体中文](CHANGELOG.md) | **English**

## 1.1.0 (Unreleased)

- Handle camelCase token fields, generate local labels, compare per-query ranks, add optional regression checks and demonstrate DevFlow task permissions.

- Improve bilingual keyword fallback and add 120-query regression checks, benchmark query reuse, usage diagnostics and per-task Agent retrieval preferences.

- Added `dk config` and `dk status`, initialization hints, SQLite integrity checks and note consistency diagnostics.
- Added retained benchmarks, vector reuse, report deltas and per-endpoint usage. See the [measured baseline](docs/baseline.en.md).
- Added opt-in hybrid context and structured citations to CLI, SDK and MCP. Remote requests remain off by default.
- Backups tolerate broken indexes. Restore verifies publication records. Added archive and upgrade checks.

- Optimized publication and rebuilds. Added batch embeddings, rate limits, retries, resume, remote diagnostics and SDK progress.
- Added offline scale and retrieval benchmarks plus MCP file hints, context budgets and result limits.
- Added space-level embedding grants, approval-aware import and sync, per-note exclusions and chunk progress.
- Added space inventory, rename and archive, on-demand sync, batch review, backlinks, backup, restore, export and TUI space selection.

- Explicit `-space` selection replaces Git auto-detection. Reads default to global. Use one target for creation and repeat the flag for combined searches.
- Added `dk import` and `Client.Import` with preview, deduplication, source tracking, draft revisions and per-file error reporting.
- Added the MIT license and contribution, conduct and security guidance.

## 0.1.0

- Added local notes, project scopes, review, revision checks, trash and restore.
- Added Go SDK, structured CLI output and Linux/macOS CI.

## 0.2.0

- Added Markdown chunking, explicit per-version grants, model-specific vector cache, reciprocal rank fusion, optional reranking and keyword fallback.
- Tested with synthetic HTTP responses. Provider-specific behavior still requires live validation.

## 0.3.0

- Added stdio MCP tools, a DayKnow skill and a DevFlow adapter example.
- Added local token estimates, pinned and file-related context, review dates and Git blob checks.

## 0.4.0

- Added Bubble Tea browsing, live keyword filtering, Glamour preview, before/after review, project switching and index diagnostics.

## 1.0.0

- Documented CLI schema 1, Go and MCP entry points, permission boundaries and recovery.
- Added race and concurrent revision checks, a keyword benchmark and four portable builds.
- Added Homebrew source installation and SHA-256 archive verification.
- The Moark preset requires provider-side validation. Token cost is a local estimate.
