// Command rook serves a dashboard of the open PRs of a GitHub repo, one page
// per repo.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/nono/rook/internal/app"
	"github.com/nono/rook/internal/board"
	"github.com/nono/rook/internal/claude"
	"github.com/nono/rook/internal/config"
	"github.com/nono/rook/internal/github"
	"github.com/nono/rook/internal/shortcut"
	"github.com/nono/rook/internal/web"
)

const usage = "usage: rook serve [--config PATH]"

// icon is the favicon of the page.
//
//go:embed rook.svg
var icon []byte

// loadTimeout limits the GitHub calls and the session scan of one page load.
// A repo that is slower gets an error banner.
const loadTimeout = 8 * time.Second

// storiesTimeout limits the scut calls of one load of the stories page. A
// search of 200 stories takes about 2 s.
const storiesTimeout = 15 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "serve" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "", "path of the config file (default: the user config directory + rook/config.toml)")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	if err := serve(ctx, *cfgPath); err != nil {
		_, _ = fmt.Fprintln(stderr, "rook:", err)
		return 1
	}
	return 0
}

func serve(ctx context.Context, cfgPath string) error {
	if cfgPath == "" {
		p, err := config.DefaultPath()
		if err != nil {
			return err
		}
		cfgPath = p
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	token, err := ghToken(ctx)
	if err != nil {
		return err
	}
	client := &github.Client{Endpoint: github.DefaultEndpoint, Token: token, HTTP: &http.Client{Timeout: loadTimeout}}
	me, err := client.Viewer(ctx)
	if err != nil {
		return err
	}
	client.Me = me
	src := newSource(client, "/proc", log.Printf, me, cfg)
	stories, err := storiesFor(cfg.Shortcut)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	log.Printf("rook: http://%s/ (user %s)", ln.Addr(), me)
	return serveHTTP(ctx, ln, web.NewHandler(src, stories, time.Now, icon))
}

// newSource gives the board of a repo at each page load, within loadTimeout,
// with the Claude Code sessions of the processes in proc.
func newSource(f app.Fetcher, proc string, logf func(format string, args ...any), me string, cfg config.Config) web.Source {
	sessions := sessionSource(proc, logf)
	return func(ctx context.Context, repo string) board.Board {
		ctx, cancel := context.WithTimeout(ctx, loadTimeout)
		defer cancel()
		return app.Load(ctx, f, sessions, me, repo, cfg, time.Now)
	}
}

// sessionSource gives the Claude Code sessions of the processes in proc. It
// gives nil, with one log line, when proc cannot be listed (not Linux) or git
// is not in the PATH.
func sessionSource(proc string, logf func(format string, args ...any)) app.Sessions {
	if _, err := os.ReadDir(proc); err != nil {
		logf("rook: no Claude Code sessions: %v", err)
		return nil
	}
	if _, err := exec.LookPath("git"); err != nil {
		logf("rook: no Claude Code sessions: %v", err)
		return nil
	}
	return func(ctx context.Context) []claude.Session {
		s, _ := claude.Find(ctx, proc)
		return s
	}
}

// storiesFor gives the stories page with scut, or nil when the config has no
// areas. It fails when areas are set and scut is not in the PATH.
func storiesFor(cfg config.Shortcut) (web.Stories, error) {
	if len(cfg.Areas) == 0 {
		return nil, nil
	}
	if _, err := exec.LookPath("scut"); err != nil {
		return nil, errors.New("scut is not in the PATH: install it, or remove the [shortcut] areas")
	}
	return storiesSource(cfg, scutRunner), nil
}

// storiesSource gives the stories page at each load, within storiesTimeout.
// It gives nil when the config has no areas.
func storiesSource(cfg config.Shortcut, run shortcut.Runner) web.Stories {
	if len(cfg.Areas) == 0 {
		return nil
	}
	c := &shortcut.Client{Run: run, Cfg: cfg}
	return func(ctx context.Context) shortcut.Page {
		ctx, cancel := context.WithTimeout(ctx, storiesTimeout)
		defer cancel()
		return c.Load(ctx, time.Now)
	}
}

// scutRunner runs scut and gives its stdout. Its error holds the first line
// of the "error" of the JSON that scut writes to stderr, else the first line
// of stderr.
func scutRunner(ctx context.Context, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "scut", args...)
	cmd.Env = append(os.Environ(), "SCUT_OUTPUT=json") // the user can set scut for text output
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if ctx.Err() != nil { // the kill gives "signal: killed": tell the cause
		return nil, fmt.Errorf("scut: %w", ctx.Err())
	}
	line, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
	var j struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(line), &j) == nil && j.Error != "" {
		line, _, _ = strings.Cut(j.Error, "\n")
	}
	if line == "" {
		return nil, fmt.Errorf("scut: %w", err)
	}
	return nil, errors.New("scut: " + line)
}

// serveHTTP serves h on ln until ctx ends. The end of ctx also cancels the
// page loads in progress, so that the stop does not wait for GitHub.
func serveHTTP(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

func ghToken(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com").Output()
	token := strings.TrimSpace(string(out))
	if err != nil {
		return "", fmt.Errorf(`no GitHub token from "gh auth token": install gh and run "gh auth login" (%w)`, err)
	}
	if token == "" {
		return "", errors.New(`no GitHub token from "gh auth token": run "gh auth login"`)
	}
	return token, nil
}
