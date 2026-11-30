// Package app reads the PRs of a repo and builds the board.
package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/nono/rook/internal/board"
	"github.com/nono/rook/internal/claude"
	"github.com/nono/rook/internal/config"
	"github.com/nono/rook/internal/github"
)

// Fetcher reads the open PRs of a repo.
type Fetcher interface {
	OpenPRs(ctx context.Context, repo string) ([]github.PR, error)
}

// sessionTimeout limits the scan of the sessions of one page load. A slow git
// then costs the page about 1.1 s at most: this timeout, then the WaitDelay
// of the git commands.
var sessionTimeout = time.Second

// Sessions gives the open Claude Code sessions.
type Sessions func(ctx context.Context) []claude.Session

// Load reads the PRs of repo and the sessions in parallel, and builds the
// board. A read that fails gives a RepoError. A nil sessions gives no sessions.
func Load(ctx context.Context, f Fetcher, sessions Sessions, me, repo string, cfg config.Config, now func() time.Time) board.Board {
	var prs []github.PR
	var err error
	var open []claude.Session
	var wg sync.WaitGroup
	wg.Go(func() { prs, err = f.OpenPRs(ctx, repo) })
	if sessions != nil {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, sessionTimeout)
			defer cancel()
			open = sessions(ctx)
		})
	}
	wg.Wait()

	var repoErrs []board.RepoError
	if err != nil {
		repoErrs = []board.RepoError{{Repo: repo, Err: strings.TrimPrefix(err.Error(), repo+": ")}}
	}
	opts := board.Options{
		Me:                me,
		ShortcutWorkspace: cfg.ShortcutWorkspace,
		Ignore:            cfg.IgnoreReviewers,
		Sessions:          open,
	}
	return board.Board{Sections: board.Build(prs, opts), Errors: repoErrs, FetchedAt: now()}
}
