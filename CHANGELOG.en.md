# Changelog

[简体中文](CHANGELOG.md) | **English**

## Unreleased

- Automatic agent saves require a value assessment. Low-value candidates are skipped before draft creation. Existing citations and reviews are unchanged.
- Knowledge validity and Git applicability are now separate. A cross-version correction preserves both notes and keeps the original task review handle.
- Context separates historical leads from current citations. MCP clients can check task reviews and record deferred attempts. Use `dk history ID --rechecks` to inspect local records.
- Run `dk space repo remember` in a bound checkout to verify Git evidence from other directories. Use `dk space repo forget` to remove the local path and keep the binding.
- The TUI refreshes notes updated by other processes, preserves reading position and explains why evidence could not be verified.
- Agent guidance covers project selection, readable notes and end-of-task reviews.

## 1.6.0

- Note lists highlight the selected title and show the space and owner beneath it, with status labels aligned to the right of the title.
- Use ↑↓ immediately after a space, owner or section change to select notes and update the preview. The space picker now previews matching titles.
- The TUI shows archive and delete shortcuts. In archived note details, press `D`, type `yes` and press `Enter` to delete permanently. The `dk delete` command still requires the full ID.
- Agents use DayKnow as their default long-term knowledge base. MCP `propose_knowledge` now defaults to `owner=agent` for automatic saves. Clients must pass `owner=user` for explicit user requests. Existing notes and CLI and SDK defaults are unchanged.

## 1.5.0

- The TUI adds scope and owner filters, asynchronous local search, creation, editing, revision diffs and archive management. Press `?` for shortcuts.
- Use `default` for shared notes. Bind projects once with `dk space bind NAME`. Unbound non-interactive submissions require an explicit target.
- Track user and agent ownership across CLI, SDK and MCP. Agent submissions default to user ownership. Filter results with `--owner`.

**Upgrade**  Scripts that write to shared storage must pass `--default` when calling `dk add` or `dk new` without a project binding. Use `dk space migrate common --dry-run` before removing an empty legacy space. The command refuses to remove a nonempty space.

**Validation**  Synthetic notes passed live Codex cross-session checks. Moark billing remains unverified. See the [ownership checks](reports/ownership.md) and [terminal checks](reports/tui.md).

## 1.4.0

- Added conflict checks, reversible supersession, revision-specific verification and source checks on sync. CLI context now includes all active named spaces by default. Use `--default` to restrict it.
- Replaced removal with `archive` and `unarchive`. Permanent document deletion requires prior archival and terminal confirmation.
- **MCP client change**  Read `structuredContent.items` for space lists, knowledge lists and every search mode. All successful tool outputs are objects.
- Added default local scanning, revision-specific findings and dynamic masking for agent reads, context and authorized remote requests. Agents access sensitive space names through aliases.
- **Upgrade notice**  Existing grants remain in effect. Previously excluded notes with detected values may now participate in remote requests after masking. Use protected tags or revoke grants to keep entire notes local. See [upgrade behavior](docs/remote.en.md#automatic-masking).

**Validation scope**  Two live Codex sessions verified conflict exclusion and replacement using synthetic notes. Conflict checks use explicit rules. Moark provider billing remains unverified. See the [management report](reports/management.md) and [privacy report](reports/privacy.md).

## 1.3.0

- **Access change** — bare `dk mcp` now starts the full hub. Use `--default` for the previous read-only scope. Fixed named connections require existing spaces. MCP rejects personal storage.
- Added create, rename, archive and restore tools with revision checks and local audit records. Use `--no-space-management` to disable them. [Upgrade guide](docs/agents.en.md#knowledge-hub)

**Validation scope**  Local checks used a temporary library, independent MCP processes and Codex tool discovery. Two live model conversations were not repeated for this release. Moark billing remains unverified.

## 1.2.0

**Upgrade notice**  The new default is `index.embedding.mode=smart`. With remote access and existing space embedding grants, future publications may send content and incur charges. To keep manual indexing, run `dk config index.embedding.mode manual` after upgrading and before writing or syncing.

**Known limitation**  The live Moark probe succeeded. Qwen3-Embedding-4B returned a 1,024-dimensional vector and reported zero tokens. Qwen3-Reranker-4B reported 150 tokens. Provider billing remains unverified. Zero reported tokens do not establish that the request was free.

- Verified a synthetic note write and a read-only lookup across two independent Codex sessions via MCP. See the [acceptance report](reports/review.md).
- Add incremental embedding on publication, failure counts, permission-aware MCP guidance, Smart duplicate detection, in-place additions and conflict review.

- Removed the `dk agent` command group, client discovery and automatic registration. Configure [MCP stdio](docs/agents.en.md#mcp-stdio) in each client. Existing `dk mcp` entries remain valid.

## 1.1.0

**Known limitations**  Live provider billing and an end-to-end write and read across two real agent sessions remain unverified in this release. Tests covered synthetic notes across local MCP processes and Codex tool discovery. Clients may still require separate tool approvals.

- Add `make install` to install the current checkout using Go's `GOBIN` or `GOPATH` settings and report PATH conflicts.
- Add local client discovery, batch MCP registration with preview, and diagnostics through `dk agent list`, `install` and `doctor`. Existing client approval rules are preserved.
- Improve Markdown passage selection for procedures and API questions. Local Smart results can include a related example. CI checks both Cobra document suites.
- Organize benchmarks by function. Add document verification on the CLI, remove the source suite and save offline CI reports as artifacts.
- Missing `review.mode`, `search.mode` and `agent.retrieval` settings now default to `smart`. Ordinary writes publish automatically after upgrade. Set `review.mode=manual` to review every write. Added review receipts, `dk history` and `dk rollback`.
- `dk search` now follows `search.mode` automatically. Existing remote preferences can send queries after upgrading. Use `--keyword` to keep scripts local.
- Added Smart routing with `--explain`, [offline routing checks](docs/benchmark.en.md#document-and-routing-checks) and [protected tags](docs/remote.en.md#local-only-notes). Detected sensitive content stays local without redaction.
- `dk stats --usage` distinguishes missing counts, reported zeros and no requests. JSON includes `token_status`.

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
