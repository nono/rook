# Shortcut stories page

## Intent

Show my Shortcut stories on one page, sorted into areas, so that I can see what to pick next and what I have in progress. The config file holds the areas and their rules. The page looks like the PR page.

## Goals

- A page at `/shortcut` with areas from the config, shown in config order.
- Each story shows once only, in the first area that matches.
- Areas that sort by priority show high priority first, with one color for each priority level.
- In an area that sorts by state, a sub-header for each state shows if a story is in progress or in review.

## Non-goals

- Changes to stories (state, owner, priority) from the page.
- A cache or a background refresh. Each page load reads fresh data, the same as the PR page.
- Pagination: an area shows all its stories.

## Anti-goals

- Cards: with real data, the five areas hold about 100 stories. Cards made the page too high (variant A, rejected on real data).
- Private data in the repo: README and tests use example values (team, epic, user).

## Constraints found

Tests on the Shortcut search (`GET stories/search?query=…`, the only search of the v4 API):

- `has:` and `!has:` on custom fields have no effect. `!has:technical-area state:"to do"` gives the same 193 stories as no filter.
- `owner:me` gives 0 stories. The mention name works.
- `OR` and `state:a,b` give 0 stories. One search for each state is necessary.
- `is:unstarted` gives "To Do" only, not "Backlog".
- `technical-area:"back end"` and `priority:high` work.
- `!is:done` works.
- A search of 193 stories takes about 1.9 s with scut.

## Approaches

Data source:

1. **Run `scut`** (picked). `scut story search QUERY --limit all --fields …` gives JSON. rook already runs `gh` and `git`. scut keeps the token in the keyring, so rook has no auth code.
2. Call the API v4 from Go. scut cannot print its token, so rook would need its own token source (a file or a keyring library): more code, and a second copy of the token.

Rule format:

- **A. Search query plus filters** (picked). The `query` goes to Shortcut as is. rook adds one search for each state, then checks the custom fields itself. Any Shortcut search feature works with no change to rook. Cost: the user must know the search quirks.
- B. Fixed keys only (`team`, `epic`, `owner`…). rook builds the query. Each new filter needs code.

Layout (three mockups, A checked with real data):

- A. Cards, same as the PR page. Rejected: too many cards.
- **B. Dense rows** (picked). One line for each story.
- C. Columns, one for each area. Needs a wide screen.

## Design

### Config

```toml
[shortcut]
# Optional. Default "Priority". The custom field that gives the priority.
priority_field = "Priority"

[[shortcut.areas]]
name   = "Priority"
query  = 'team:example-team technical-area:"back end"'
states = ["Backlog", "To Do"]
has    = ["Priority"]
sort   = ["priority"]

[[shortcut.areas]]
name    = "To categorize"
query   = "team:example-team"
states  = ["Backlog", "To Do"]
has     = ["Priority"]
missing = ["Technical Area"]
sort    = ["priority"]

[[shortcut.areas]]
name   = "Example workstream"
query  = 'epic:"Example epic"'
states = ["Backlog", "To Do"]
sort   = ["priority"]

[[shortcut.areas]]
name   = "In progress"
query  = "owner:example-user"
states = ["In Progress", "In Review"]
sort   = ["state", "priority"]

[[shortcut.areas]]
name  = "Assigned"
query = "owner:example-user !is:done"
sort  = ["priority"]
```

Keys of an area:

- `name`: required, unique.
- `query`: required. Sent to Shortcut as is.
- `states`: optional. With states, rook runs one search for each state, with `state:"NAME"` added to the query. Without states, it runs the query once.
- `has`: optional. Custom field names that must have a value.
- `missing`: optional. Custom field names that must have no value.
- `sort`: optional, a list of `"priority"` and `"state"`. `"priority"`: the order of the priority field values in Shortcut, and stories with no priority go last. `"state"`: the order of the `states` list. `"state"` needs `states`. The last tie-break is always the most recent update first, then the story ID.

The config check at start fails on: a missing `name` or `query`, a duplicate name, an unknown sort key, `"state"` in `sort` with no `states`. Unknown keys fail as they do now.

The `[shortcut]` section is optional. Without areas, the home page has no link, and `/shortcut` gives 404.

### Data

At each load of `/shortcut`, rook runs at the same time:

- one `scut story search` for each area and state, with `--limit all --fields id,name,app_url,story_type,workflow_state,epic,owners,fields,updated_at`;
- `scut field values PRIORITY_FIELD`, for the order of the priority values;
- `scut whoami`, for my mention name, at the first load only. rook keeps the value after the first success, and runs the call again at the next load after a failure. The PR page never needs Shortcut.

Then, for each area in config order, rook keeps the stories that are not in an earlier area and that pass `has` and `missing`, and sorts them. The search index can lag: a story that a `state:"X"` search returns, but whose current state is not in `states`, does not match the area, and can match a later area (builder call).

If a search fails, the page shows a red error bar with the area name and the error, and that area shows no stories. The other areas still show. A story that only a failed search would have matched can then show in a later area. If the priority field read fails, the error bar shows and the rows show no priority color. If `scut whoami` fails, the error bar shows and the rows show all the owners.

At start, if areas are set and `scut` is not in the PATH, rook fails with a clear error.

### Page

The bar and the sections are the same as the PR page: title "Rook · Stories", fetch time, Refresh button. Each area is a gray section with its name, a count and a hint. The count is the number of stories. The hint is the `query`, as typed. Each section holds a white box of rows. An empty area shows "nothing".

One row:

```
▌ HIGH    sc-4702  Batch the stock updates of the nightly j…  Example epic  To Do  BUG  johndoe  12d
```

- Left bar and pill: the priority color. Stories with no priority: no pill, light gray bar.
- `sc-NNNN`, then the title. The title links to `app_url` (new tab). A long title ends with "…", and the full title is in a tooltip.
- Epic name, if any.
- State pill: amber for "In Progress", purple for "In Review", gray for the other states.
- A "BUG" pill for stories of type bug.
- The mention names of the owners other than me, in small gray text (builder call: search gives only `mention_name`, so no initials and no extra member call). "Me" is the mention name from `scut whoami`.
- Age of the last update, as on the PR page.

Priority colors, by the position of the value in the Shortcut field: red `#dc2626`, orange `#ea580c`, amber `#ca8a04`, blue `#2563eb`, gray `#9ca3af`. A sixth value or more takes the gray. The left bar uses the priority color in all areas.

Sub-headers: in an area whose `sort` starts with `"state"`, rows are under one sub-header for each state of `states`, in that order. A state with no stories has no sub-header.

The home page gets a "Shortcut stories" link to `/shortcut` when areas are set.

### Code

- `internal/config`: the `Shortcut` struct, its areas, and the checks.
- `internal/shortcut` (new): runs scut (through a function type, so that tests give fake JSON), parses the stories, and builds the areas: first match, `has` and `missing`, sort. It has no HTML.
- `internal/web`: the `/shortcut` route and `stories.html`.
- `main.go`: builds the source from the config.

### Spec

A new `## Stories` section in the README holds the rules of `internal/shortcut`: first match, the filters, the sort, the error case. It changes in the same commit as a rule, the same way `## Groups` does. The `Config` section of the README gets the `[shortcut]` keys, with example values.

### Tests

- Config: the valid example, and each check that fails.
- `internal/shortcut`: first match across areas, `has` and `missing`, sort by priority (with a missing priority), sort by state then priority, the update tie-break, one search for each state, a failed search.
- Web: the page renders the rows, the sub-headers, the priority pill and the error bar. `/shortcut` gives 404 with no areas.

## Left to the builder

- The exact CSS, close to the B mockup and the PR page.
- The `--fields` names and the JSON parsing: check them with scut.
- The quoting of state names in the query (`state:"To Do"`).
- How the hint shows a long query.
