# Shortcut Stories Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `/shortcut` page that lists Shortcut stories in areas from the config, one dense row for each story.

**Architecture:** `internal/config` reads `[shortcut]` and its areas. `internal/shortcut` runs `scut` through a function type, parses the JSON, and builds the areas (first match, `has`/`missing`, sort). `internal/web` renders `stories.html`. `main.go` wires the `scut` runner.

**Tech Stack:** Go (version in `go.mod`), `html/template`, `github.com/BurntSushi/toml`, the `scut` CLI.

**Spec:** `docs/design/2026-11-30-shortcut-stories-design.md`

## Global Constraints

- Run `make check` before each commit (`AGENTS.md`).
- Work on a branch, not on `main`: `git switch -c shortcut-stories`.
- Commit messages: a short description with a capital letter and no final period, no prefix, then the `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` line. Write multi-line messages to a file and use `git commit -F`.
- No private data in the repo: README, tests and comments use example values (`example-team`, `example-user`, `Example epic`, `example-ws`). Never the real workspace, team, epic or people.
- Comments and docs: ASD-STE100 Simplified Technical English, few words.
- rook is single-user: document rare limits, do not add code for them.
- This plan file is temporary: delete it in the last commit before merge.

## Review Focus

1. A story that two areas match shows in the first area only, and the count of the second area does not include it. → Task 2 `TestBuildFirstMatch`.
2. One failed search: the error bar names the area, that area is empty, the other areas still show. → Task 3 `TestLoadSearchError`, Task 4 `TestStoriesPageError`.
3. `scut whoami` fails at the first load and works at the second: the second load gets "me", and a third load does not run `whoami` again. → Task 3 `TestLoadWhoamiCache`.
4. A story that a `state:"To Do"` search returns but that is now "In Progress" does not match the area, and can match a later area. → Task 2 `TestBuildStaleState`.
5. A priority value that is not in the field values (renamed in Shortcut) sorts as no priority, with no color, and does not crash. → Task 2 `TestBuildUnknownPriority`.

---

### Task 0: Branch

- [ ] Run `git switch -c shortcut-stories`. Commit the design doc and this plan: `Add the design of the Shortcut stories page`.

### Task 1: Config

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Interfaces:**
- Produces:
  ```go
  type Shortcut struct {
      PriorityField string `toml:"priority_field"` // default "Priority"
      Areas         []Area `toml:"areas"`
  }
  type Area struct {
      Name    string   `toml:"name"`
      Query   string   `toml:"query"`
      States  []string `toml:"states"`
      Has     []string `toml:"has"`
      Missing []string `toml:"missing"`
      Sort    []string `toml:"sort"` // "priority", "state"
  }
  // Config gets: Shortcut Shortcut `toml:"shortcut"`
  ```

- [ ] **Step 1: Write the failing tests**
  - `TestLoadShortcut`: load the five areas of the spec's config example. Assert `reflect.DeepEqual` on `cfg.Shortcut`, with `PriorityField == "Priority"`.
  - `TestLoadShortcutPriorityField`: `priority_field = "Urgency"` gives `"Urgency"`.
  - `TestLoadShortcutBad`: with `mustFail`, one case for each check, each with the wanted error text:
    - no name → `area 1: no name`
    - no query → `area "A": no query`
    - duplicate name → `area "A": duplicate name`
    - `sort = ["age"]` → `area "A": unknown sort key "age"`
    - `sort = ["state"]` with no states → `area "A": sort "state" needs states`
    - `[[shortcut.areas]]` with `foo = 1` → `unknown keys: shortcut.areas.foo`
- [ ] **Step 2: Run them to see them fail.** Run: `go test ./internal/config/` Expected: FAIL (`Shortcut` undefined).
- [ ] **Step 3: Add the types, the default and the checks in `Config.check`.** Error text as in Step 1.
- [ ] **Step 4: Run the tests.** Run: `go test ./internal/config/` Expected: PASS.
- [ ] **Step 5: Add the `[shortcut]` keys to the `## Config` section of the README**, with the spec's example (example values only) and one comment line per key. Say that `owner:me` does not work and to write the mention name.
- [ ] **Step 6: `make check`, then commit:** `Read the Shortcut areas from the config`.

### Task 2: Build the areas

**Files:**
- Create: `internal/shortcut/shortcut.go`
- Test: `internal/shortcut/shortcut_test.go`

**Interfaces:**
- Consumes: `config.Area` (Task 1).
- Produces:
  ```go
  type Story struct {
      ID        int
      Name      string
      URL       string            // JSON app_url
      Type      string            // JSON type: "bug", "feature", "chore"
      State     string            // JSON state.name
      Epic      string            // JSON epic.name, "" for none
      Owners    []string          // JSON owners[].mention_name
      Fields    map[string]string // JSON fields
      UpdatedAt time.Time         // JSON updated_at
  }
  type Row struct {
      Story
      Priority string   // value of the priority field, "" for none
      Level    int      // index of Priority in the field values, -1 for none or unknown
      Others   []string // Owners without me
  }
  type Group struct {
      State string // "" when the area does not sort by state first
      Rows  []Row
  }
  type Area struct {
      Name  string
      Hint  string // the query, as typed
      Count int
      Groups []Group
  }
  // Result is what the searches of one area gave.
  type Result struct {
      Stories []Story
      Err     error
  }
  func Build(areas []config.Area, results []Result, priorityField string, priorities []string, me string) []Area
  ```
  `results[i]` is the union of the searches of `areas[i]`, deduplicated by ID.

- [ ] **Step 1: Write the failing tests** (table helpers allowed; one story constructor `st(id, state, prio string, ...)`):
  - `TestBuildFirstMatch`: story 1 matches areas A and B. A has it, B does not, `B.Count` excludes it.
  - `TestBuildHasMissing`: `has = ["Priority"]` drops a story with no Priority; `missing = ["Technical Area"]` drops a story with one.
  - `TestBuildSortPriority`: priorities `["Highest","High","Medium","Low","Lowest"]`; stories Low, none, Highest, High → order Highest, High, Low, none; `Level` 0, 1, 3, -1.
  - `TestBuildTieBreak`: same priority: the most recent `UpdatedAt` first; same time: the lower ID first.
  - `TestBuildSortState`: `states = ["In Progress","In Review"]`, `sort = ["state","priority"]` → two groups in that order, each sorted by priority. A state with no story has no group.
  - `TestBuildNoStateGroups`: `sort = ["priority"]` → one group with `State == ""`. An area with no stories → one group with no rows, `Count == 0`.
  - `TestBuildStaleState`: area A (`states = ["To Do"]`) gets a story now in "In Progress"; A drops it, and a later area B with no states gets it.
  - `TestBuildStateCase`: config "To do" matches story state "To Do" (`strings.EqualFold`).
  - `TestBuildUnknownPriority`: Priority "Urgent", not in the values → `Level == -1`, sorts with no-priority stories, `Priority == "Urgent"` kept for the text.
  - `TestBuildErrorArea`: `Result.Err != nil` → the area has no rows, and its stories (none) block nothing.
  - `TestBuildOthers`: owners `["example-user","johndoe"]`, me `"example-user"` → `Others == ["johndoe"]`; me `""` → both.
- [ ] **Step 2: Run them to see them fail.** Run: `go test ./internal/shortcut/` Expected: FAIL (package has no code).
- [ ] **Step 3: Implement `Build`.** For each area in order: skip stories already taken; when `States` is set, keep only stories whose state is in it (EqualFold); check `Has`/`Missing` on `Fields`; mark the kept IDs as taken; sort with `slices.SortStableFunc` on the `Sort` keys, then `UpdatedAt` desc, then ID asc. A missing priority sorts after all levels.
- [ ] **Step 4: Run the tests.** Run: `go test ./internal/shortcut/` Expected: PASS.
- [ ] **Step 5: Add `## Stories` to the README** after `## Groups`: areas in config order; first match; one search for each state, then the state check (stale index); `has`/`missing`; sort keys and tie-break; a failed search empties its area and can let a story fall to a later area. In `AGENTS.md`, extend the spec line: "`## Stories` is the spec of `internal/shortcut`".
- [ ] **Step 6: `make check`, then commit:** `Sort Shortcut stories into areas`.

### Task 3: Run scut

**Files:**
- Create: `internal/shortcut/scut.go`
- Test: `internal/shortcut/scut_test.go`, `internal/shortcut/testdata/search.json`, `internal/shortcut/testdata/values.json`, `internal/shortcut/testdata/whoami.json`

**Interfaces:**
- Consumes: `Build`, `Story`, `Result`, `Area` (Task 2); `config.Shortcut` (Task 1).
- Produces:
  ```go
  // Runner runs scut with args and gives its stdout.
  type Runner func(ctx context.Context, args ...string) ([]byte, error)
  type Page struct {
      Areas     []Area
      Errors    []string // "AREA: error", "priority field: error", "whoami: error"
      FetchedAt time.Time
  }
  type Client struct {
      Run Runner
      Cfg config.Shortcut
      // me: cached mention name, guarded by a mutex; set after the first success only.
  }
  func (c *Client) Load(ctx context.Context, now func() time.Time) Page
  ```

Exact scut calls:
- search: `story search QUERY --limit all --fields id,name,app_url,story_type,workflow_state,epic,owners,fields,updated_at`; with states, QUERY is `area.Query + " state:\"" + state + "\""`, one call per state.
- priority: `field values PRIORITY_FIELD` → JSON array of `{"name": …}` in Shortcut order.
- me: `whoami` → JSON object with `mention_name`.

The testdata files hold example values only. Shape of one search entry (from scut): `{"id":4702,"name":"…","type":"bug","state":{"name":"To Do"},"owners":[{"mention_name":"johndoe"}],"epic":{"name":"…"},"fields":{"Priority":"High"},"app_url":"https://app.shortcut.com/example-ws/story/4702","updated_at":"2026-11-18T09:17:17.758Z"}`. `epic` can be absent or null.

- [ ] **Step 1: Write the failing tests** with a fake `Runner` that records the args (mutex: calls run in parallel) and answers by the first args:
  - `TestLoadArgs`: one area with two states and one without → the recorded searches are exactly the three queries above, plus one `field values Priority` and one `whoami`.
  - `TestLoadParse`: `testdata/search.json` → a Row with all `Story` fields set, `Epic == ""` for a null epic.
  - `TestLoadDedup`: the same story from two state searches of one area shows once.
  - `TestLoadSearchError`: the search of area A fails → `Errors` holds `A: …`, A has no rows, area B has its rows.
  - `TestLoadPriorityError`: `field values` fails → error `priority field: …`, rows have `Level == -1`.
  - `TestLoadWhoamiCache`: whoami fails, then works: load 1 gives error `whoami: …` and `Others` holds all owners; load 2 drops me from `Others`; load 3 runs no `whoami`.
- [ ] **Step 2: Run them to see them fail.** Run: `go test ./internal/shortcut/` Expected: FAIL (`Client` undefined).
- [ ] **Step 3: Implement `Client.Load`.** All searches, `field values` and (when me is not cached) `whoami` run at the same time (`sync.WaitGroup.Go`, as `app.Load` does). A search error makes the area's `Result.Err`; the error text is the first line of the error. Then `Build`.
- [ ] **Step 4: Run the tests.** Run: `go test -race ./internal/shortcut/` Expected: PASS.
- [ ] **Step 5: `make check`, then commit:** `Read Shortcut stories with scut`.

### Task 4: Page

**Files:**
- Create: `internal/web/stories.html`
- Modify: `internal/web/handler.go`, `internal/web/home.html`
- Test: `internal/web/handler_test.go`

**Interfaces:**
- Consumes: `shortcut.Page`, `shortcut.Area`, `shortcut.Row` (Tasks 2-3).
- Produces:
  ```go
  // Stories gives the stories page. It is called at each load of /shortcut.
  type Stories func(ctx context.Context) shortcut.Page
  func NewHandler(src Source, stories Stories, now func() time.Time, icon []byte) http.Handler
  ```
  A nil `stories`: `/shortcut` gives 404 and the home page has no link.

Page rules (from the spec):
- Bar: `<h1><a href="/">Rook</a> Stories</h1>`, the fetch time, the Refresh button, as `page.html`. Title `Stories · Rook`. `Cache-Control: no-store`.
- Errors: one `<div class="err">` each.
- Each area: gray `section` with name, count, hint (the query; long text ends with "…", full text in `title`). A white rows box. No rows: `<div class="empty">nothing</div>`.
- A group with `State != ""` gets a sub-header `<div class="sub">STATE</div>`.
- Row: left bar and pill in the priority color; `sc-ID`; title as a link to `URL`, `target="_blank" rel="noopener"`, one line with ellipsis and `title` = full name; epic; state pill; `BUG` pill when `Type == "bug"`; `Others` as small gray text; age with the existing `shortAge`.
- Priority colors by `Level`: 0 `#dc2626`, 1 `#ea580c`, 2 `#ca8a04`, 3 `#2563eb`, 4 and more `#9ca3af`. Level -1: no pill (unless `Priority != ""`, then a gray pill with its text), bar `#e5e7eb`.
- State pill: "In Progress" amber (`#fef3c7`/`#92400e`), "In Review" purple (`#ede9fe`/`#5b21b6`), others gray. Compare with EqualFold.
- CSS: start from the B mockup rows (grid of columns) and the `page.html` sections.
- Home: a link `<a href="/shortcut">Shortcut stories</a>` under the form when `stories != nil`.

- [ ] **Step 1: Update the existing `serve` helper to pass a stories func, and write the failing tests:**
  - `TestStoriesPage`: a sample page with two areas → status 200, area names in order, `sc-4702`, the title link, the `HIGH` pill text, the epic, the state pill, `johndoe`, `12d`, the `Cache-Control: no-store` header.
  - `TestStoriesSubHeaders`: an area with groups "In Progress" and "In Review" → two `class="sub"` in that order.
  - `TestStoriesPriorityColors`: Levels 0..5 and -1 → the expected colors in the HTML.
  - `TestStoriesPageError`: `Errors: ["A: boom"]` → one `class="err"` with that text, and the other area's row shows.
  - `TestStoriesEscape`: a story name with `<b>` is escaped.
  - `TestStoriesNotConfigured`: nil stories → `/shortcut` 404, home page without `/shortcut` link. With stories → home page has the link.
- [ ] **Step 2: Run them to see them fail.** Run: `go test ./internal/web/` Expected: FAIL.
- [ ] **Step 3: Add the route, the template funcs (`prioColor(level int) string`, `stateTone(state string) string`), `stories.html` and the home link.**
- [ ] **Step 4: Run the tests.** Run: `go test ./internal/web/` Expected: PASS.
- [ ] **Step 5: `make check`, then commit:** `Show the Shortcut stories page`.

### Task 5: Wire scut in main

**Files:**
- Modify: `main.go`, `README.md`
- Test: `main_test.go`

**Interfaces:**
- Consumes: `shortcut.Client`, `shortcut.Runner` (Task 3); `web.Stories`, `web.NewHandler` (Task 4).
- Produces: `func storiesSource(cfg config.Shortcut, run shortcut.Runner) web.Stories` (nil when `cfg.Areas` is empty); `func scutRunner(ctx context.Context, args ...string) ([]byte, error)`.

- [ ] **Step 1: Write the failing tests:**
  - `TestStoriesSourceNil`: no areas → nil.
  - `TestStoriesSource`: one area and a fake runner → the page has the area, and the call runs within `storiesTimeout`.
  - `TestStoriesTimeout`: `storiesTimeout` is between 10 s and 30 s.
- [ ] **Step 2: Run them to see them fail.** Run: `go test .` Expected: FAIL.
- [ ] **Step 3: Implement.** `storiesTimeout = 15 * time.Second` (a large search takes about 2 s; GitHub keeps `loadTimeout`). `scutRunner` runs `exec.CommandContext(ctx, "scut", args...)`, gives stdout, and on error adds the first line of stderr to the error. In `serve`, when areas are set and `exec.LookPath("scut")` fails, return `scut is not in the PATH: install it, or remove the [shortcut] areas`. Pass `storiesSource(cfg.Shortcut, scutRunner)` to `NewHandler`.
- [ ] **Step 4: Run the tests.** Run: `go test .` Expected: PASS.
- [ ] **Step 5: README:** in `## Run`, the `/shortcut` page, and that rook runs `scut` at each load of it (`scut auth login` first; scut must be in the systemd PATH, as `gh` and `git`).
- [ ] **Step 6: Run the real page.** Start `go run . serve` with a local config that has the user's real areas (outside the repo), open `/shortcut`, check the five areas and their counts against the counts of the mockup script (15 / 17 / 13 / 24 / 27, give or take changes since). Stop the server.
- [ ] **Step 7: `make check`, then commit:** `Wire scut into rook serve`.
- [ ] **Step 8: Before merge, delete this plan** in its own commit: `Remove the implementation plan of the stories page`.
