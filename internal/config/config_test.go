package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustFail(t *testing.T, content, want string) {
	t.Helper()
	_, err := Load(write(t, content))
	if err == nil {
		t.Fatalf("Load(%q): no error, want one with %q", content, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("Load(%q): error %q does not contain %q", content, err, want)
	}
}

func TestLoadFull(t *testing.T) {
	cfg, err := Load(write(t, `
listen = "127.0.0.1:9000"
shortcut_workspace = "ws"
ignore_reviewers = ["rabbit"]
`))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Listen:            "127.0.0.1:9000",
		ShortcutWorkspace: "ws",
		IgnoreReviewers:   []string{"rabbit"},
		Shortcut:          Shortcut{PriorityField: "Priority"},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadDefaultListen(t *testing.T) {
	cfg, err := Load(write(t, ``))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:7878" {
		t.Fatalf("Listen = %q, want 127.0.0.1:7878", cfg.Listen)
	}
}

func TestLoadRejectsUnknownKey(t *testing.T) {
	mustFail(t, "repo = [\"a/b\"]", "unknown keys: repo")
}

// The repos key is gone: each repo has its own page.
func TestLoadRejectsOldRepos(t *testing.T) {
	mustFail(t, `repos = ["o/a"]`, "unknown keys: repos")
}

func TestLoadRejectsNonLoopback(t *testing.T) {
	mustFail(t, "listen = \"0.0.0.0:7878\"", "loopback")
	mustFail(t, "listen = \":7878\"", "loopback")
	for _, ok := range []string{"localhost:1", "127.0.0.1:1", "[::1]:1"} {
		if _, err := Load(write(t, "listen = \""+ok+"\"")); err != nil {
			t.Errorf("listen %q: %v", ok, err)
		}
	}
}

func TestLoadMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nope.toml")
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("err = %v, want one with %q", err, path)
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/x")
	got, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if got != "/x/rook/config.toml" {
		t.Fatalf("DefaultPath() = %q", got)
	}
}

const shortcutExample = `
[shortcut]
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
`

func TestLoadShortcut(t *testing.T) {
	cfg, err := Load(write(t, shortcutExample))
	if err != nil {
		t.Fatal(err)
	}
	todo := []string{"Backlog", "To Do"}
	want := Shortcut{PriorityField: "Priority", Areas: []Area{
		{Name: "Priority", Query: `team:example-team technical-area:"back end"`, States: todo, Has: []string{"Priority"}, Sort: []string{"priority"}},
		{Name: "To categorize", Query: "team:example-team", States: todo, Has: []string{"Priority"}, Missing: []string{"Technical Area"}, Sort: []string{"priority"}},
		{Name: "Example workstream", Query: `epic:"Example epic"`, States: todo, Sort: []string{"priority"}},
		{Name: "In progress", Query: "owner:example-user", States: []string{"In Progress", "In Review"}, Sort: []string{"state", "priority"}},
		{Name: "Assigned", Query: "owner:example-user !is:done", Sort: []string{"priority"}},
	}}
	if !reflect.DeepEqual(cfg.Shortcut, want) {
		t.Fatalf("got %+v, want %+v", cfg.Shortcut, want)
	}
}

func TestLoadShortcutPriorityField(t *testing.T) {
	cfg, err := Load(write(t, "[shortcut]\npriority_field = \"Urgency\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Shortcut.PriorityField != "Urgency" {
		t.Fatalf("PriorityField = %q, want Urgency", cfg.Shortcut.PriorityField)
	}
}

func TestLoadShortcutBad(t *testing.T) {
	for want, content := range map[string]string{
		"area 1: no name":                     "[[shortcut.areas]]\nquery = \"q\"\n",
		`area "A": no query`:                  "[[shortcut.areas]]\nname = \"A\"\n",
		`area "A": duplicate name`:            "[[shortcut.areas]]\nname = \"A\"\nquery = \"q\"\n[[shortcut.areas]]\nname = \"A\"\nquery = \"r\"\n",
		`area "A": unknown sort key "age"`:    "[[shortcut.areas]]\nname = \"A\"\nquery = \"q\"\nsort = [\"age\"]\n",
		`area "A": sort "state" needs states`: "[[shortcut.areas]]\nname = \"A\"\nquery = \"q\"\nsort = [\"state\"]\n",
		"unknown keys: shortcut.areas.foo":    "[[shortcut.areas]]\nname = \"A\"\nquery = \"q\"\nfoo = 1\n",
	} {
		mustFail(t, content, want)
	}
}
