package shortcut

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nono/rook/internal/config"
)

func testdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fake is a scut that records its calls. By default, each search gives
// testdata/search.json and the other calls work.
type fake struct {
	mu     sync.Mutex
	calls  [][]string
	search func(query string) ([]byte, error)
	values func() ([]byte, error)
	whoami func() ([]byte, error)
}

func newFake(t *testing.T) *fake {
	search, values, whoami := testdata(t, "search.json"), testdata(t, "values.json"), testdata(t, "whoami.json")
	return &fake{
		search: func(string) ([]byte, error) { return search, nil },
		values: func() ([]byte, error) { return values, nil },
		whoami: func() ([]byte, error) { return whoami, nil },
	}
}

func (f *fake) run(_ context.Context, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, args)
	f.mu.Unlock()
	switch {
	case len(args) > 2 && args[0] == "story" && args[1] == "search":
		return f.search(args[2])
	case len(args) == 3 && args[0] == "field" && args[1] == "values":
		return f.values()
	case len(args) == 1 && args[0] == "whoami":
		return f.whoami()
	}
	return nil, errors.New("unknown call: " + strings.Join(args, " "))
}

func (f *fake) count(first string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c[0] == first {
			n++
		}
	}
	return n
}

var fixed = func() time.Time { return t0 }

func client(f *fake, areas ...config.Area) *Client {
	return &Client{Run: f.run, Cfg: config.Shortcut{PriorityField: "Priority", Areas: areas}}
}

func TestLoadArgs(t *testing.T) {
	f := newFake(t)
	c := client(f,
		config.Area{Name: "A", Query: "team:example-team", States: []string{"Backlog", "To Do"}},
		config.Area{Name: "B", Query: "owner:example-user !is:done"})
	c.Load(context.Background(), fixed)
	fields := "id,name,app_url,story_type,workflow_state,epic,owners,fields,updated_at"
	want := [][]string{
		{"field", "values", "Priority"},
		{"story", "search", "owner:example-user !is:done", "--limit", "all", "--fields", fields},
		{"story", "search", `team:example-team state:"Backlog"`, "--limit", "all", "--fields", fields},
		{"story", "search", `team:example-team state:"To Do"`, "--limit", "all", "--fields", fields},
		{"whoami"},
	}
	got := slices.Clone(f.calls)
	slices.SortFunc(got, func(x, y []string) int { return strings.Compare(strings.Join(x, " "), strings.Join(y, " ")) })
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls:\n%q\nwant:\n%q", got, want)
	}
}

func TestLoadParse(t *testing.T) {
	p := client(newFake(t), config.Area{Name: "A", Query: "q", Sort: []string{"priority"}}).Load(context.Background(), fixed)
	if len(p.Errors) != 0 || !p.FetchedAt.Equal(t0) {
		t.Fatalf("errors %v, fetched %v", p.Errors, p.FetchedAt)
	}
	rows := p.Areas[0].Groups[0].Rows
	want := Row{
		Story: Story{
			ID: 4702, Name: "Batch the stock updates of the nightly job",
			URL: "https://app.shortcut.com/example-ws/story/4702", Type: "bug", State: "To Do",
			Epic: "Example epic", Owners: []string{"example-user", "johndoe"},
			Fields:    map[string]string{"Priority": "High", "Technical Area": "Back end"},
			UpdatedAt: time.Date(2026, 11, 18, 9, 17, 17, 758000000, time.UTC),
		},
		Priority: "High", Level: 1, Others: []string{"johndoe"},
	}
	if len(rows) != 2 || !reflect.DeepEqual(rows[0], want) {
		t.Fatalf("rows[0] = %+v\nwant %+v", rows[0], want)
	}
	if rows[1].Epic != "" || rows[1].Level != -1 || rows[1].Type != "feature" {
		t.Fatalf("rows[1] = %+v", rows[1])
	}
}

func TestLoadDedup(t *testing.T) {
	p := client(newFake(t), config.Area{Name: "A", Query: "q", States: []string{"To Do", "to do"}}).Load(context.Background(), fixed)
	if p.Areas[0].Count != 2 {
		t.Fatalf("count = %d, want 2", p.Areas[0].Count)
	}
}

func TestLoadSearchError(t *testing.T) {
	f := newFake(t)
	ok := f.search
	f.search = func(q string) ([]byte, error) {
		if q == "qa" {
			return nil, errors.New("scut: bad query\nmore")
		}
		return ok(q)
	}
	p := client(f, config.Area{Name: "A", Query: "qa"}, config.Area{Name: "B", Query: "qb"}).Load(context.Background(), fixed)
	if !reflect.DeepEqual(p.Errors, []string{"A: scut: bad query"}) {
		t.Fatalf("errors = %q", p.Errors)
	}
	if p.Areas[0].Count != 0 || p.Areas[1].Count != 2 {
		t.Fatalf("counts = %d, %d", p.Areas[0].Count, p.Areas[1].Count)
	}
}

func TestLoadBadJSON(t *testing.T) {
	f := newFake(t)
	f.search = func(string) ([]byte, error) { return []byte("{"), nil }
	p := client(f, config.Area{Name: "A", Query: "q"}).Load(context.Background(), fixed)
	if len(p.Errors) != 1 || !strings.HasPrefix(p.Errors[0], "A: ") {
		t.Fatalf("errors = %q", p.Errors)
	}
}

func TestLoadPriorityError(t *testing.T) {
	f := newFake(t)
	f.values = func() ([]byte, error) { return nil, errors.New("no field") }
	p := client(f, config.Area{Name: "A", Query: "q"}).Load(context.Background(), fixed)
	if !reflect.DeepEqual(p.Errors, []string{"priority field: no field"}) {
		t.Fatalf("errors = %q", p.Errors)
	}
	for _, r := range p.Areas[0].Groups[0].Rows {
		if r.Level != -1 {
			t.Fatalf("level = %d, want -1", r.Level)
		}
	}
}

func TestLoadWhoamiCache(t *testing.T) {
	f := newFake(t)
	works := f.whoami
	f.whoami = func() ([]byte, error) { return nil, errors.New("keyring locked") }
	c := client(f, config.Area{Name: "A", Query: "q", Sort: []string{"priority"}})

	p := c.Load(context.Background(), fixed)
	if !reflect.DeepEqual(p.Errors, []string{"whoami: keyring locked"}) || len(p.Areas[0].Groups[0].Rows[0].Others) != 2 {
		t.Fatalf("load 1: errors %q, others %v", p.Errors, p.Areas[0].Groups[0].Rows[0].Others)
	}
	f.whoami = works
	p = c.Load(context.Background(), fixed)
	if len(p.Errors) != 0 || !reflect.DeepEqual(p.Areas[0].Groups[0].Rows[0].Others, []string{"johndoe"}) {
		t.Fatalf("load 2: errors %q, others %v", p.Errors, p.Areas[0].Groups[0].Rows[0].Others)
	}
	c.Load(context.Background(), fixed)
	if n := f.count("whoami"); n != 2 {
		t.Fatalf("whoami ran %d times, want 2", n)
	}
}
