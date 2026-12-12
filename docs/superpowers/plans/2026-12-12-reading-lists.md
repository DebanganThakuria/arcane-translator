# Reading Lists Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Put every novel on one of six reading lists, placed automatically from reading progress with user overrides, and browse them as Library tabs.

**Architecture:** A `novel_lists` table stores each novel's list and whether the user picked it. One placement function in `backend/service/lists.go` derives the automatic list from the novel, its last chapter and its check row; every reading-state change calls it, and startup calls it for every novel. The novel list query joins the table, so tabs are a SQL filter and every novel in the API carries its list.

**Tech Stack:** Go 1.26, net/http ServeMux, mattn/go-sqlite3; SvelteKit with Svelte 5 runes.

**Spec:** `docs/superpowers/specs/2026-12-12-reading-lists-design.md`

## Global Constraints

- List ids, in tab order: `caught_up`, `reading`, `plan_to_read`, `on_hold`, `dropped`, `completed`. Labels: Caught up, Reading, Plan to read, On hold, Dropped, Completed.
- `on_hold` and `dropped` are never placed automatically.
- A pick stays until a new chapter of that novel is translated, which clears the pick.
- The `novels` table is not altered; new state lives in `novel_lists`, created on start.
- No em-dashes in copy, comments or commits. Commit only when the user asks.
- Bookkeeping failures (placing a list) are logged and never fail the user's action.

## Review Focus

- A novel added through the add page shows up in Plan to read at once, without a restart (Task 3 test via `placeNovel` after create).
- A restart never overwrites a pick (Task 1 repo test: `SaveAutoList` after `PickList` keeps the pick).
- An unknown list id on `GET /novels?list=` or `PUT /novels/{id}/list` is a 400, never stored (Task 4 handler validation via `models.ParseReadingList`).
- Deleting a novel removes its list row, so counts stay right (Task 1 repo test).
- A tab combined with search and filters returns a count that matches its page (Task 1 repo test on `QueryNovels` with `List` and `Search`).

---

### Task 1: List storage

**Files:**
- Modify: `backend/repo/sqlite.go` (schema), `backend/repo/repo.go`, `backend/models/models.go`, `backend/models/query.go`
- Test: `backend/repo/repo_test.go`

**Interfaces:**
- Produces in `models`:
  - `type ReadingList string` with constants `ListCaughtUp`, `ListReading`, `ListPlanToRead`, `ListOnHold`, `ListDropped`, `ListCompleted` (values above); `var ReadingLists = []ReadingList{...}` in tab order; `func ParseReadingList(s string) (ReadingList, bool)`.
  - `Novel` gains non-column fields `List ReadingList json:"list,omitempty"`, `ListPicked bool json:"list_picked,omitempty"`, `NewChapterAt int64 json:"new_chapter_at,omitempty"`, `LastCheckedAt int64 json:"last_checked_at,omitempty"`.
  - `NovelQuery` gains `List ReadingList` (empty means all).
- Produces in `repo.Repo`:
  - `GetShelfNovels() ([]*models.ShelfNovel, error)`: every novel (LEFT JOIN, so unstarted ones have `LastChapterNumber == 0`), replacing `GetStartedNovels`.
  - `GetShelfNovel(id string) (*models.ShelfNovel, error)`
  - `SaveAutoList(novelID string, list models.ReadingList, at int64) error`: upsert that leaves a picked row alone.
  - `PickList(novelID string, list models.ReadingList, at int64) error`
  - `ClearListPick(novelID string) error`
  - `CountNovelsByList() (map[models.ReadingList]int, error)`
- `QueryNovels` and `GetNovelByID` select `n.*` plus `COALESCE` of `l.list`, `l.picked`, `k.new_chapter_at`, `k.last_checked_at` from LEFT JOINs on `novel_lists l` and `novel_checks k`, and `QueryNovels` filters `l.list = ?` when `List` is set (count query too).

- [ ] **Step 1: Write the failing test `TestNovelLists`** in `repo_test.go`: seed novels `a`, `b`, `c`; `SaveAutoList(a, reading)`, `SaveAutoList(b, caught_up)`; `PickList(c, dropped)`; then `SaveAutoList(c, reading)` and assert `GetNovelByID(c).List == dropped && ListPicked`; `ClearListPick(c)` then `SaveAutoList(c, reading)` gives `reading`, not picked; `QueryNovels{List: reading}` returns `[a c]` with count 2, and with `Search` matching only `a` returns `[a]`, count 1; `CountNovelsByList()` is `{reading: 2, caught_up: 1}`; after `DeleteNovel(a)` the `novel_lists` table has no row for `a`.
- [ ] **Step 2: Run** `cd backend && go test ./repo -run TestNovelLists`; expect a build failure on the missing methods.
- [ ] **Step 3: Implement** the table (`novel_lists`: `novel_id TEXT PRIMARY KEY`, `list TEXT NOT NULL`, `picked INTEGER NOT NULL DEFAULT 0`, `updated_at INTEGER NOT NULL DEFAULT 0`, plus `idx_novel_lists_list`), the model types, the scan of the four joined columns (extend `scanNovel` to write into a given `*Novel`), the repo methods, the joined queries, and the `DeleteNovel` row delete. `SaveAutoList` uses `ON CONFLICT(novel_id) DO UPDATE SET list = excluded.list, updated_at = excluded.updated_at WHERE novel_lists.picked = 0`.
- [ ] **Step 4: Run** `go test ./repo`; expect PASS, including `TestNovelChecks` moved to `GetShelfNovels`.

### Task 2: Placement rule

**Files:**
- Create: `backend/service/lists.go`, `backend/service/lists_test.go`
- Delete from `backend/service/novel_service.go`: `GetCaughtUpNovels`, `isCaughtUp`; delete `backend/service/novel_service_test.go` (its cases move to `TestAutoList`).

**Interfaces:**
- Consumes: Task 1 repo methods, `models.ShelfNovel`.
- Produces: `func autoList(novel *models.ShelfNovel) models.ReadingList`; `func placeNovel(r repo.Repo, novelID string)` (logs failures); `func placeAllNovels(r repo.Repo) error`.

- [ ] **Step 1: Write the failing test `TestAutoList`**, a table on `autoList`:

| Case | Source | Status | Last chapter | Next link | NewChapterAt | Want |
|---|---|---|---|---|---|---|
| never started | twkan | Ongoing | 0 | "" | 0 | plan_to_read |
| more to read | 69shuba | Ongoing | 10 | `https://www.69shuba.com/txt/74405/123` | 0 | reading |
| no next link | twkan | Ongoing | 36 | "" | 0 | caught_up |
| book page placeholder | 69shuba | Ongoing | 419 | `https://www.69shuba.com/book/74405.htm` | 0 | caught_up |
| end placeholder | twkan | Ongoing | 123 | `https://twkan.com/txt/98234/end.html` | 0 | caught_up |
| finished | 69shuba | Completed | 399 | `https://www.69shuba.com/book/84040.htm` | 0 | completed |
| new chapter found | twkan | Ongoing | 36 | `https://twkan.com/txt/60148/59012345` | 900 | caught_up |
| unknown source, link | gone | Ongoing | 5 | `https://x/1` | 0 | reading |
| unknown source, none | gone | Ongoing | 5 | "" | 0 | caught_up |

- [ ] **Step 2: Run** `go test ./service -run TestAutoList`; expect FAIL (undefined).
- [ ] **Step 3: Implement** `autoList` (rule order as in the table: unstarted, found new chapter, real next link, completed, else caught up; a nil source takes any non-empty link as real), `placeNovel` (get shelf novel, `SaveAutoList` with `time.Now().Unix()`), `placeAllNovels` (one `SaveAutoList` per `GetShelfNovels` row).
- [ ] **Step 4: Run** `go test ./service`; expect PASS.

### Task 3: Keep lists current

**Files:**
- Modify: `backend/service/translation_service.go`, `backend/service/novel_service.go`, `backend/main.go`
- Test: `backend/service/translation_service_test.go`

**Interfaces:**
- Consumes: `placeNovel`, `placeAllNovels`, `repo.ClearListPick`.
- Produces: `NovelService.PlaceAllNovels() error`, called from `main` before serving (log, do not exit, on error).

- [ ] **Step 1: Extend the fake `chapterRepo`** with `GetShelfNovel` and `SaveAutoList` recording the saved list, and add to `TestRefreshNextChapterURL` a `wantList` column: `caught_up` for the two "new chapter" cases (found link) and for the "no new chapter" cases; none for the not-fetched case.
- [ ] **Step 2: Run** `go test ./service -run TestRefreshNextChapterURL`; expect FAIL.
- [ ] **Step 3: Call `placeNovel`** after: `CreateNovel` in `ExtractNovelDetails`; chapter creation in `TranslateFirstChapter` and `TranslateChapter` (after `ClearNewChapter` and `ClearListPick`); the check record in `RefreshNextChapterURL`; `UpdateNovel` in `RefreshNovel`; `DeleteChapter` in the novel service. Call `PlaceAllNovels` from `main`.
- [ ] **Step 4: Run** `go test ./service`; expect PASS.

### Task 4: List API

**Files:**
- Modify: `backend/handler/novel_handler.go`, `backend/handler/handler.go`, `backend/service/novel_service.go`

**Interfaces:**
- Produces:
  - `GET /novels?list=<id>`: 400 `Unknown list` for an id `ParseReadingList` rejects.
  - `GET /lists`: `{"all": n, "caught_up": n, ...}` with every list id present (zero included).
  - `PUT /novels/{id}/list` with `{"list": "<id>"}` picks; `{"list": ""}` clears the pick and places automatically; replies with the novel. 400 on an unknown id.
  - `NovelService.ListCounts() (map[string]int, error)`, `NovelService.SetNovelList(novelID, list string) (*models.Novel, error)`.
  - Removes `GET /shelves/caught_up`.
- [ ] **Step 1: Implement** the handlers and service methods.
- [ ] **Step 2: Run** `bash ~/.claude/skills/go-backend/scripts/go_check.sh backend`; expect all checks passed.

### Task 5: Library tabs, badge and picker

**Files:**
- Modify: `web/src/lib/types.ts`, `web/src/lib/api/novels.ts`, `web/src/routes/library/+page.svelte`, `web/src/lib/components/NovelCard.svelte`, `web/src/routes/novel/[id]/+page.svelte`
- Delete: `web/src/lib/components/CaughtUpShelf.svelte`; `getCaughtUp` and the `ShelfNovel` type.

**Interfaces:**
- Consumes: Task 4 endpoints.
- Produces: `type ReadingList`, `READING_LISTS: { id: ReadingList; label: string }[]` in `types.ts`; `getListCounts(): Promise<Record<string, number>>`; `setNovelList(id: string, list: ReadingList | ''): Promise<Novel>`; `NovelQuery.list`.

- [ ] **Step 1: Library tabs.** A tab row (All plus the six lists, each with its count) above the filters, bound to the `list` URL param through the existing `setParam(key, value, fallback)` with fallback `all`; the shelf is removed; an empty tab shows an EmptyState naming the list.
- [ ] **Step 2: Card.** `NovelCard` shows a "New chapter" badge when `new_chapter_at` is set, and for a `caught_up` novel shows "checked … ago" or "not checked yet" in place of the updated time.
- [ ] **Step 3: Picker.** A "List" row in the novel page's details with a select: Automatic, then the six lists; it shows the current list (Automatic when not picked) and calls `setNovelList`, updating the page's novel from the reply and toasting the new list.
- [ ] **Step 4: Run** `cd web && npm run check && npx prettier --check src`; expect 0 errors and clean formatting.

### Task 6: Try it on a copy of the library

- [ ] Build the backend into the scratchpad, copy the live DB with `sqlite3 … ".backup"`, run on port 8099, and confirm the log shows the start-up placement and `GET /lists` counts add up to the novel count.
- [ ] In the dev frontend with `fetch` pointed at 8099: each tab lists its novels with the right count; pick Dropped on a Reading novel and see it move; set it back to Automatic.
- [ ] Update `CHANGELOG.md` (the Caught up shelf entry becomes the lists entry) and stop the scratch servers.
