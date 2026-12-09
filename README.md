# Rook

Rook is a local web page that sorts the open pull requests of a GitHub repo into five groups. Each repo has its own page. An other page shows your Shortcut stories in areas (see [Stories](#stories)). It tells you what to do next and what waits for someone else.

## Groups

Each PR goes into the first group that matches, in the order of this list. The page shows the groups from top to bottom: Review, WIP, Conflict, Waiting, then Team.

For a PR that you did not author:

1. **Review**: your review is requested from you, not from a team ("not reviewed" or "requested again").
2. **Review**: you reviewed it before, your last verdict is not an approval, and your last review is on a commit other than the head ("new commits").
3. **Team**: all the other PRs.

For your own PRs, drafts included:

4. **WIP**: the CI is red or pending.
5. **WIP**: no review is requested from a person or a team, and no person reviewed it ("no reviewer").
6. **WIP**: a Claude Code session is open on the PR's branch ("Claude").
7. **Conflict**: the PR has a git conflict.
8. **Waiting**: all the other PRs.

Your verdict is your last review that approves or requests changes. A reply in a review thread does not change it. Reviews by bots, by the PR author and by the logins in `ignore_reviewers` do not count.

A Claude Code session is a `claude` process whose directory is a git checkout of the PR's repo, on a local branch with the name of the PR's branch. The repo comes from the remote of the branch's upstream (else `origin`): a branch made from a branch of another remote matches only after `git push -u origin`. A `cd` in a Bash command of the session does not move its directory, so start the session in the worktree of the PR, or enter that worktree with the Claude Code worktree tool. An open session counts, idle or not. A session never moves a PR that you did not author, but each card with a session shows the Claude logo. This works on Linux only, with `git` in the PATH.

Each card of your PRs, drafts included, shows the CodeRabbit logo and a count when the PR has unresolved review threads that CodeRabbit started. A thread that you replied to counts until it is resolved. The logo does not change the group. Only the last 10 threads of a PR count: more threads make each page load cost more of the GitHub rate limit.

## Stories

The page `/shortcut` shows Shortcut stories in the areas of the `[shortcut]` config, from top to bottom in config order. Each story goes into the first area that matches. A story matches an area when:

1. a search of the area gives it. With `states`, rook runs one search for each state, with `state:"NAME"` added to the `query`. Without `states`, it runs the `query` once.
2. with `states`, the state of the story is in the list (case does not count). The search index can be late: a story that moved to another state can match a later area.
3. each field of `has` has a value, and each field of `missing` has none. Write the field names exactly as in Shortcut, case included: rook does not check them, and a wrong name has no value in any story.

The sort keys of `sort` apply in order. `"priority"`: the order of the values of the priority field in Shortcut, highest first; a story with no priority, or with a value that is not in the list, goes last. `"state"`: the order of `states`. Then the most recent update goes first, then the lower story ID. When `"state"` is the first sort key, the area has one sub-header for each state that has stories. scut keeps the field values in its cache for one hour: a new order of the priority values shows after that time.

The row of a story shows its priority color, ID, title, epic, state, a "bug" label, a "blocked" label when a story that blocks it is not done, the owners other than you, and the age of its last update.

If a search of an area fails, the page shows the error and the area shows no stories. A story of that area can then match a later area. rook reads your mention name with `scut whoami` at the first load that works, and keeps it.

Limit: the Shortcut API can give a short list of the custom fields of a story. rook does not check for this, so a field that is not in the list counts as empty for `has` and `missing`.

## Install

```sh
go install github.com/nono/rook@latest
```

Rook reads the GitHub token from `gh auth token`. Log in with `gh auth login` first.

## Config

Write `~/.config/rook/config.toml`. All the keys are optional, but the file must exist.

```toml
# Optional. Default "127.0.0.1:7878". Rook accepts only a loopback address.
listen = "127.0.0.1:7878"

# Optional: makes the sc-NNNN tags links to the Shortcut stories.
shortcut_workspace = "example-ws"

# Optional: logins that are not persons (bots that show as users).
ignore_reviewers = []

# Optional: the stories page at /shortcut. Without areas, the page is off.
[shortcut]
# Optional. Default "Priority". The custom field that gives the priority.
priority_field = "Priority"

[[shortcut.areas]]
name   = "Priority"                                  # required, unique
query  = 'team:example-team technical-area:"back end"' # required, a Shortcut search
states = ["Backlog", "To Do"]                        # optional: one search for each state
has    = ["Priority"]                                # optional: fields that must have a value
sort   = ["priority"]                                # optional: "priority" and "state"

[[shortcut.areas]]
name    = "To categorize"
query   = "team:example-team"
states  = ["Backlog", "To Do"]
has     = ["Priority"]
missing = ["Technical Area"]                         # optional: fields that must have no value

[[shortcut.areas]]
name   = "In progress"
query  = "owner:example-user"
states = ["In Progress", "In Review"]
sort   = ["state", "priority"]                       # "state": the order of states

[[shortcut.areas]]
name  = "Assigned"
query = "owner:example-user !is:done"
sort  = ["priority"]
```

The query goes to Shortcut as is. Shortcut search ignores `has:` on custom fields, and gives no stories for `owner:me` and for `OR`: use `has`, `missing`, `states`, and your mention name. See [Stories](#stories) for the rules.

## Run

```sh
rook serve                  # or: rook serve --config PATH
```

Open <http://127.0.0.1:7878/>, type a repo (`example-org/example-repo`) or paste a GitHub URL of the repo or of one of its PRs, and submit. The page of the repo is `/github/example-org/example-repo`. Each page load reads fresh data from GitHub.

With `[shortcut]` areas in the config, <http://127.0.0.1:7878/shortcut> shows the stories, and the home page links to it. Rook runs [scut](https://github.com/nono/scut) at each load of that page: install it and run `scut auth login` first. Without scut in the PATH, rook does not start.

A config with the old `repos` key fails at start: remove the key.

To start rook at login, write `~/.config/systemd/user/rook.service`:

```ini
[Unit]
Description=Rook dashboard

[Service]
ExecStart=%h/go/bin/rook serve
Restart=on-failure
RestartSec=30

[Install]
WantedBy=default.target
```

Rook runs `gh` at start, `git` at each load of a repo page, and `scut` at each load of the stories page. If `gh`, `git` or `scut` is not in the PATH that `systemctl --user show-environment` gives, add its directory to the unit, for example `Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin:/bin`.

If rook cannot start (network or `gh` not ready at login, or an error in the config), it stops and systemd starts it again 30 s later, with no end. For an error that does not go away, such as a bad config, read the cause with `journalctl --user -u rook`, fix it, and run `systemctl --user restart rook`.

Then run `systemctl --user enable --now rook`.

## Develop

```sh
go test ./...
golangci-lint run
```
