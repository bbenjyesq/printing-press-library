---
title: "feat: lexis-plus secondary sources (California treatises) and the /LexisTreatise skill"
type: feat
status: ready-to-build
date: 2026-12-24
cli: library/other/lexis-plus
skill: skills/LexisTreatise
---

# feat: lexis-plus secondary sources and the /LexisTreatise skill

## 1. Overview

Extend the existing `lexis-plus-pp-cli` so it can search, browse, download, and read
**California secondary sources** (treatises, practice guides, forms sets) on the
attorney's own Lexis+ subscription, and add a companion skill, `/LexisTreatise`, that
turns a research question into searches, pulls the applicable sections to the Mac,
reads them, and answers from them.

Decisions already made (do not reopen):

| Question | Decision |
|---|---|
| New CLI or extend? | **Extend `lexis-plus` only.** No standalone CLI. |
| Repo | **This repo** (`bbenjyesq/printing-press-library`). |
| Download scope | **Section level**, as broad as reasonably possible, saved locally on the Mac, **at most 60 files per run**. No whole-treatise command. |
| Jurisdiction | **California only**, enforced by the tool. |
| Tooling | Use the **Printing Press** skill for traffic discovery and for the patch/publish conventions. |

## 2. What exists today (verified in source, 2026-12-24)

- `internal/cli/lexis_session.go` — hand-written session: reuses the signed-in browser
  cookies, runs the search box (`GET /search/` then `GET /f/Search/queue/response/{id}`),
  and delivers Word files through the Download dialog's job
  (`POST /f/DeliveryToolbar/CreateMultiDocJobAsync`, then `/f/delivery/{id}/status`,
  `/f/delivery/{id}`, `/f/SharedStorage/sharedStorageDelivery`).
- California lock: constant `lexisCAFilter = "jur:1:62,26"` sent as `pdpsf`.
- Content types are hard-coded for two kinds only: Cases (`urn:hlct:5`, `urn:pct:30`)
  and Codes (`urn:hlct:15`, `urn:pct:83`). **There is no secondary-source support.**
- Pull ledger: `retrievals.jsonl` (cite, title, kind, doc id, path, format, matter,
  timestamp, sha256). `batch` skips what is already pulled, paces requests 1.5 s apart,
  and refuses more than 60 citations.
- `--matter` tagging, `matter list/show/binder`, `citecheck text` (page-marked text),
  `readDocText` (reads .docx/.txt), `internal/docx` (writes .docx).
- Skills in this repo: `skills/LexisResearch` (with `scripts/lexis.sh` and
  `scripts/lexis-session.sh ensure`, which checks and renews the Lexis+ sign-in).

## 3. Blocking prerequisite

On 2026-12-17 the Lexis+ **website itself** failed every download: the job was created,
then `/f/delivery/{id}` and `/f/delivery/{id}/status` both returned 404 and the site
showed "An unexpected error occurred." The CLI mirrors those calls and failed the same
way. **Do not start the build until a manual download on the Lexis+ website succeeds.**
If the website works but the CLI does not, Lexis changed the delivery addresses: capture
the new flow first (Phase 1, flow F) and repair `deliver()` before anything else.

## 4. What is not known yet (Phase 1 must answer every row)

Nothing below may be guessed or written from memory. Each answer comes from captured
traffic on the Mac.

| # | Unknown | Why it matters |
|---|---|---|
| U1 | How a search is limited to **secondary materials** (content-type value; the analog of `urn:hlct:5`) | Scoping `secondary search` |
| U2 | How a search is limited to **one source** (one treatise) and to **several sources** | `--source` |
| U3 | The request difference between **terms-and-connectors** and **natural-language** search (today the CLI always sends `pdqttype=and`) | `--mode` |
| U4 | Result-list shape for a non-citation search: title, source name, section heading, doc id/path, snippet, total, paging | `secondary search` output |
| U5 | Whether `jur:1:62,26` also scopes secondary materials, or whether California secondary sources are selected by source, not jurisdiction | The California lock |
| U6 | How the list of **sources in the subscription** is obtained (browse/Explore Content request) and its shape | `secondary sources` |
| U7 | **Table of contents**: the request to open a source's TOC, expand a node, and the node shape (id, title, depth, leaf/branch, doc id) | `secondary toc`, chapter pulls |
| U8 | The **delivery descriptor** for a treatise section (`contentType`, `productContentTypeId`, `activeContentName`, and the `retrieveoptions` the dialog sends for secondary content) | `secondary get` |
| U9 | Whether the TOC supports **multi-select delivery** (several sections in one job) and its request | Fewer requests per chapter |
| U10 | Where a section shows its **currency** (release/supplement date) | Stale-authority warning |
| U11 | The exact **connector and wildcard set** Lexis+ accepts (from the site's own search-help page) | `secondary lint` |
| U12 | What the site returns when a source is **outside the subscription** | Clear error instead of a failed job |

## 5. Design

### 5.1 Commands (new group `secondary`)

All commands are hand-written, go through `lexisSession`, carry `// pp:data-source ...`
and the matching `cmd.Annotations["pp:data-source"]`, honor `--dry-run` via
`writeDryRun`, and return JSON with `--json`/`--agent`.

| Command | Source | What it does |
|---|---|---|
| `secondary sources [--refresh]` | live, cached | Lists the California secondary sources the subscription includes: name, short alias, source id, publisher. Cached locally; `--refresh` re-reads. |
| `secondary search "<query>" [--mode boolean\|natural] [--source <alias>]... [--limit N]` | live | Searches California secondary materials. Default mode: `boolean` when the query contains a connector, else `natural`. Returns rank, source, section heading/cite, doc id, snippet, and `pulled: true` when already in the local library. |
| `secondary lint "<query>"` | computed | Offline check of a terms-and-connectors query: balanced parentheses and quotes, valid connectors, flags natural-language phrasing. Operator set comes from U11. |
| `secondary toc <source> [--node <id>] [--depth N]` | live, cached | Prints a source's table of contents as a tree with node ids; marks nodes already pulled. |
| `secondary get <doc-id\|node-id>... [--matter M] [--out DIR] [--format docx\|pdf]` | live | Downloads the named sections as Word files. Skips sections already pulled unless `--force`. |
| `secondary pull --node <id> [--plan] [--matter M]` | live | Downloads **every section under a TOC node** (a chapter or part). `--plan` lists what would be pulled, with the count, and downloads nothing. |
| `secondary pull --from-search "<query>" --top N` | live | Downloads the top N results of a search. |
| `secondary text <doc-id\|path> [--find "<phrase>"]` | local | Plain text of a pulled section, for reading. `--find` prints the matching passages with their headings. |
| `secondary library list [--source S] [--matter M]` | local | What is on the Mac: source, section, date pulled, path. |
| `secondary library search "<words>"` | local | Full-text search over pulled sections (SQLite FTS in the existing local store). No request to Lexis+. |

### 5.2 The 60-file rule

- One run downloads **at most 60 sections**. `get`, `pull --node`, and `pull --from-search`
  all share the cap. Over the cap, the command stops before the first request and reports
  the count; `pull --node` then suggests the child nodes to pull separately.
- Requests stay paced about 1.5 seconds apart, as `batch` does now.
- Already-pulled sections are skipped and **do not count** toward the 60, so a chapter
  larger than 60 sections finishes across several runs the attorney starts.
- Every run is started by the attorney (or by the skill at the attorney's request). **No
  command loops across runs, schedules itself, or walks a whole treatise.** This is a
  deliberate limit tied to the subscription's terms, not a technical one. Do not add a
  flag that removes it.

### 5.3 California lock

- `secondary sources` returns only sources classified as California (per U5/U6). Keep a
  small curated alias file (`internal/cli/secondary_sources_ca.json`) mapping short names
  to source ids, filled from the live list, so `--source` accepts plain names.
- `secondary search` with no `--source` searches **all California secondary sources**; it
  never searches national or other-state sources. A `--source` that is not on the
  California list is refused with a plain message.
- No flag widens the jurisdiction. A federal or other-state need is out of scope.

### 5.4 Local library layout (on the Mac)

```
~/Downloads/Lexis Downloads/Secondary/<Source short name>/<Chapter>/<Section cite - heading>.docx
```

- Ledger: reuse `retrievals.jsonl` with `kind: "secondary"` plus new fields `source`,
  `source_id`, `node_id`, `heading`, `currency` (U10). Existing readers must tolerate the
  new kind (check `matter list`, `matter binder`, `brief gaps`).
- Text index: on each successful pull, extract text (`readDocText`) and index it for
  `library search`. Index is rebuildable from the files (`secondary library reindex`).
- `--matter` works as it does for cases; `matter binder` gains a "Secondary sources"
  group after statutes.

### 5.5 Code layout

Small files, one responsibility each, all under `internal/cli/`:

```
lexis_secondary.go            command group wiring
lexis_secondary_search.go     search request + result parsing (U1-U5)
lexis_secondary_sources.go    source list + California alias map (U5, U6)
lexis_secondary_toc.go        TOC fetch, node tree, cache (U7)
lexis_secondary_pull.go       get / pull, the 60 cap, pacing, skip logic (U8, U9)
lexis_secondary_library.go    library list/search/reindex, text
lexis_secondary_lint.go       offline query lint (U11)
*_test.go for each            fake-server tests; no test calls Lexis+
```

Supporting changes in `lexis_session.go`: `authority.Kind` gains `"secondary"`;
`docDescriptor` and `retrieveOptions` gain a secondary branch (U8); `lexisSession` gets
an overridable base URL so tests can point at `httptest` (the current host check compares
against the constant `lexisDomain` and must compare against the session's base host).
Register the group in `root.go` beside `newCaseCmd`.

### 5.6 The `/LexisTreatise` skill (`skills/LexisTreatise/`)

Mirror `skills/LexisResearch` (SKILL.md, `scripts/`, `references/`, `learnings.md`).
Reuse its `lexis.sh` and `lexis-session.sh` (copy; skills must be self-contained).

Workflow the SKILL.md prescribes:

1. **Session check** with `lexis-session.sh ensure`, exactly as `/LexisResearch` does.
2. **Local first.** `secondary library search` for the question's key terms. If the
   library already answers it, read from disk and skip Lexis+.
3. **Plan searches.** Write 2-3 terms-and-connectors queries (narrow, medium, broad) and
   one natural-language query. Run each query through `secondary lint` before sending.
   `references/boolean-search.md` holds the query-drafting method (built from U11): term
   variants and root expanders, proximity before `and`, phrase vs. proximity, when to
   restrict to one source, how to widen a zero-hit query and narrow a flooded one.
4. **Search and triage.** Run the queries; merge and de-duplicate results; rank by
   relevance and by source; show the attorney the short list (source, section, why).
5. **Pull.** Download the selected sections (and, when asked, the surrounding chapter
   with `pull --node`), within the 60 cap, tagged with `--matter` when one is named.
6. **Read and answer.** Read the pulled text; answer the question with section-level
   cites (source, chapter, section, heading) and the section's currency date; list the
   primary authorities the treatise relies on.
7. **Mandatory caveat in every answer.** A treatise is a finding aid, not authority. Any
   case or statute taken from it must be pulled and verified (`/lexispull`,
   `/LexisResearch`) before it is cited in a filing. Never quote a case from a treatise's
   description of it.

Commands the skill accepts: `/LexisTreatise <question>`, `/LexisTreatise pull <source>
<chapter>`, `/LexisTreatise toc <source>`, `/LexisTreatise library`.

## 6. Build phases (run on the Mac, in order)

**Phase 0 — Preflight**
1. A manual Word download on the Lexis+ website succeeds (Section 3).
2. `git pull` this repo; create branch `feat/lexis-plus-secondary-sources`.
3. `cd library/other/lexis-plus && go build ./... && go test ./...` pass.
4. `lexis-plus-pp-cli doctor` and `cite check "2 Cal.5th 1074"` succeed; one
   `case get` succeeds end to end.
5. Read the Printing Press skill's own instructions for capturing traffic against an
   already-published CLI, and follow them. If the skill offers only full generation or a
   full reprint, **do not reprint**: use it for capture only and hand-write the commands
   (a reprint would regenerate the tree and put the hand-written Lexis layer at risk).

**Phase 1 — Discovery capture** (attorney at the keyboard, about 20 minutes)

Record these flows in the signed-in browser, one capture per flow, sanitized (no
cookies or auth headers in anything committed):

| Flow | Action in Lexis+ |
|---|---|
| A | Open the list of secondary sources, narrow to California |
| B | Natural-language search across California secondary materials |
| C | Terms-and-connectors search across the same |
| D | Either search limited to one treatise |
| E | Open one treatise's table of contents; expand a chapter to its sections |
| F | Open one section; download it as Word |
| G | In the TOC, select several sections and download them together (if offered) |
| H | Open a source that is not in the subscription (if one is visible) |

Deliverable: `.manuscripts/<run-id>/discovery/secondary-traffic-analysis.md` answering
U1-U12 with the request, the parameters that vary, and a trimmed sample response for
each. **Gate: every unknown is answered or marked "not offered by Lexis+" before coding.**

**Phase 2 — Session layer.** Base-URL override; secondary branch in the delivery
descriptor; search function that takes mode, sources, and paging. Tests against a fake
server built from the Phase 1 samples.

**Phase 3 — Read-only commands.** `sources`, `search`, `lint`, `toc`. Live smoke test
of each. No downloads yet.

**Phase 4 — Downloads.** `get`, `pull --plan`, `pull --node`, `pull --from-search`; the
60 cap, pacing, skip logic, ledger fields, folder layout.

**Phase 5 — Library.** `text`, `library list/search/reindex`; ledger readers tolerate
`kind: "secondary"`; `matter binder` group.

**Phase 6 — Skill.** `skills/LexisTreatise` per 5.6; update `skills/LexisResearch` and
the `/lexispull` skill descriptions only to point treatise questions at the new skill.

**Phase 7 — Verify and ship.** Section 7 checks, then the PR per Section 8.

## 7. Acceptance tests

Automated (no network):
- Search parsing, TOC tree building, delivery descriptor, and lint, each against Phase 1
  samples.
- The cap: 61 targets refuses before any request; 61 targets with 5 already pulled
  proceeds with 56; `--plan` makes no delivery request.
- A non-California `--source` is refused.
- `go build ./... && go vet ./... && govulncheck ./... && go test ./...` and
  `python3 .github/scripts/verify-skill/verify_skill.py --dir library/other/lexis-plus/`.

Live (attorney's session, on the Mac):
1. `secondary sources` lists California sources and nothing else.
2. A terms-and-connectors query and a natural-language query on the same issue both
   return results; `--source` narrows to one treatise.
3. `secondary toc <source>` shows chapters; `--node` shows that chapter's sections.
4. `secondary get` on one section saves a Word file in the Section 5.4 folder, logged.
5. `secondary pull --node <chapter> --plan` reports the count; without `--plan` it
   downloads at most 60 and a second run skips them all.
6. `secondary library search` finds a phrase from a pulled section with Lexis+ offline.
7. `/LexisTreatise <a real question>` returns an answer with section cites, the currency
   date, the primary-authority list, and the caveat.
8. Regression: `/lexispull` on one case and one statute still works.

## 8. Shipping rules for this repo

- This is a feature on an **already-published CLI**, so it is a normal hand-authored PR,
  not a new-CLI or reprint PR. Branch `feat/lexis-plus-secondary-sources`; commits
  `feat(lexis-plus): ...`.
- Add one file per customization under
  `library/other/lexis-plus/.printing-press-patches/`, written as reprint guards (for
  example `secondary-sources-are-hand-written-and-california-locked`,
  `secondary-pulls-are-capped-at-60-per-run`). Note in each that the request shapes are a
  moving target a regen must re-discover.
- Add the new commands to `novel_features` in `.printing-press.json`; update the CLI's
  `README.md` and `SKILL.md`. Any new external `--flag` in `SKILL.md` goes in
  `COMMON_FLAGS`.
- **Do not edit** `registry.json`, `cli-skills/pp-*/SKILL.md`, `CHANGELOG.md`,
  `.printing-press-release.json`, or `var version`. Do not touch the `creator` block.
- Commit sanitized discovery notes under `.manuscripts/`; never commit raw captures,
  cookies, or downloaded treatise text (add test fixtures only as short, synthetic
  samples in the captured shape).
- After merge, rebuild the Mac binary:
  `go build -o ~/printing-press/library/lexis-plus/lexis-plus-pp-cli ./cmd/lexis-plus-pp-cli`.

## 9. Risks

| Risk | Handling |
|---|---|
| Lexis+ changes its addresses again | Fake-server tests localize the break; `LEXIS_DEBUG` output; re-run the affected Phase 1 flow |
| Delivery outage recurs | Phase 0 gate; skill reports "Lexis+ downloads are failing on the website too" when the website pattern (job created, then 404) appears |
| Subscription terms on downloading and storage | Section-level only, 60 per run, attorney-started runs, no whole-treatise walk. The attorney should confirm the agreement's download and storage provisions; if they are narrower than this design, lower the cap |
| Treatise text treated as authority | Skill caveat (5.6 step 7) in every answer |
| Stale supplements | Currency date stored and shown; `pull --force` refreshes |
| Source not in subscription | U12 error surfaced plainly; source dropped from the alias list |

## 10. Kickoff prompt (paste into Claude Code on the Mac, in this repo)

> Read `docs/plans/2026-12-24-001-feat-lexis-plus-secondary-sources-plan.md` and build
> it. Start with Phase 0 and stop after each phase to show me the result before going on.
> Use the Printing Press skill for the Phase 1 traffic capture and follow this repo's
> AGENTS.md. Do not reprint the CLI. Do not guess any Lexis+ request shape: every unknown
> in Section 4 must be answered from captured traffic first. Walk me through the browser
> steps one at a time.
