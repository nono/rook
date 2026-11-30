# One page per repo

## Intent

Show the PRs of each repo on its own page, at `/github/{owner}/{repo}`, not the PRs of all the repos on one page. The home page has one input to go to the page of a repo.

## Approaches

1. **Server redirect** (picked): the home form submits with GET to `/`. The server checks the value and sends a 303 redirect. No JavaScript.
2. JavaScript on the form: builds the URL in the browser. It needs a second check on the server for the repo route anyway.

For the `repos` config key, three options: remove it (picked), keep it as links on the home page, or keep it as an allowlist. Removed: any repo that the token can read works.

## Design

Routes:

- `GET /`: home page with one form, `<input name="repo">`, submitted with GET to `/`.
- `GET /?repo=VALUE`: the server trims spaces and accepts `owner/name` or a GitHub URL such as `https://github.com/owner/name` (with or without the scheme, `www.`, a trailing `/`, `.git`, or more path such as `/pulls`). Owner and name contain letters, digits, `.`, `_` and `-` only. A valid value gives a 303 redirect to `/github/owner/name`. A bad value shows the home page again with an error, status 400.
- `GET /github/{owner}/{repo}`: the five groups for that repo. The title and the `<h1>` show `owner/repo`. A "Rook" link goes to `/`. A bad owner or name gives 404.
- `GET /favicon.svg`: no change.

Code:

- `web.Source` takes the repo: `func(ctx, repo string) board.Board`.
- `app.Load` reads one repo and the sessions in parallel. A failed read (repo not found, no access, timeout) shows the red banner.
- Remove `Board.ShowRepo` and the repo line on cards.
- Remove the `repos` config key. An old config file with it fails at start with `unknown keys: repos`.
- Rook sends the owner and name to GitHub as typed. GitHub ignores case, and session matching uses the name that GitHub returns.

Docs: the README `Config` and `Run` sections change.

## Non-goals

- A list of repos on the home page.
- Hosts other than github.com.
