package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nono/rook/internal/board"
	"github.com/nono/rook/internal/shortcut"
)

func sampleRow(id int, name, state string, level int, prio string) shortcut.Row {
	return shortcut.Row{
		Story: shortcut.Story{
			ID: id, Name: name, URL: "https://app.shortcut.com/example-ws/story/1",
			Type: "feature", State: state, UpdatedAt: now.Add(-12 * 24 * time.Hour),
		},
		Priority: prio, Level: level,
	}
}

func samplePage() shortcut.Page {
	r := sampleRow(4702, "Batch the stock updates", "To Do", 1, "High")
	r.URL = "https://app.shortcut.com/example-ws/story/4702"
	r.Type = "bug"
	r.Blocked = true
	r.Epic = "Example epic"
	r.Others = []string{"johndoe"}
	return shortcut.Page{
		Areas: []shortcut.Area{
			{Name: "Priority", Hint: `team:example-team technical-area:"back end"`, Count: 1, Groups: []shortcut.Group{{Rows: []shortcut.Row{r}}}},
			{Name: "In progress", Hint: "owner:example-user", Count: 2, Groups: []shortcut.Group{
				{State: "In Progress", Rows: []shortcut.Row{sampleRow(11, "Retry the printer job", "In Progress", -1, "")}},
				{State: "In Review", Rows: []shortcut.Row{sampleRow(12, "Show the tote ID", "In Review", 2, "Medium")}},
			}},
			{Name: "Assigned", Hint: "owner:example-user !is:done", Groups: []shortcut.Group{{}}},
		},
		FetchedAt: now,
	}
}

// serveStories runs a request on a handler with a stories source (nil for
// none).
func serveStories(t *testing.T, stories Stories, path string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewHandler(func(context.Context, string) board.Board { return board.Board{} }, stories, func() time.Time { return now }, testIcon)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "127.0.0.1:7878"
	h.ServeHTTP(rec, req)
	return rec
}

func pageOf(p shortcut.Page) Stories {
	return func(context.Context) shortcut.Page { return p }
}

func TestStoriesPage(t *testing.T) {
	rec := serveStories(t, pageOf(samplePage()), "/shortcut")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d, Cache-Control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if i, j := strings.Index(body, ">Priority<"), strings.Index(body, ">In progress<"); i < 0 || j < i {
		t.Fatalf("areas out of order: %d, %d", i, j)
	}
	for _, want := range []string{
		"<title>Stories · Rook</title>", `<a href="/">Rook</a>`, "Refresh",
		"Data from " + now.Local().Format("2006-01-02 15:04:05"),
		"sc-4702", `href="https://app.shortcut.com/example-ws/story/4702" target="_blank" rel="noopener"`,
		`title="Batch the stock updates"`, ">High<", "Example epic", ">To Do<", ">bug<", ">blocked<", "johndoe", "12d",
		`team:example-team technical-area:&#34;back end&#34;`, "nothing",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
	if n := strings.Count(body, ">blocked<"); n != 1 {
		t.Errorf("%d blocked pills, want 1", n)
	}
}

func TestStoriesSubHeaders(t *testing.T) {
	body := serveStories(t, pageOf(samplePage()), "/shortcut").Body.String()
	i := strings.Index(body, `<div class="sub">In Progress</div>`)
	j := strings.Index(body, `<div class="sub">In Review</div>`)
	if i < 0 || j < i || strings.Count(body, `class="sub"`) != 2 {
		t.Fatalf("sub-headers at %d, %d; count %d", i, j, strings.Count(body, `class="sub"`))
	}
}

func TestStoriesPriorityColors(t *testing.T) {
	for level, want := range map[int]string{0: "#dc2626", 1: "#ea580c", 2: "#ca8a04", 3: "#2563eb", 4: "#9ca3af", 5: "#9ca3af", -1: "#e5e7eb"} {
		if got := prioColor(level); got != want {
			t.Errorf("prioColor(%d) = %q, want %q", level, got, want)
		}
	}
	body := serveStories(t, pageOf(samplePage()), "/shortcut").Body.String()
	if !strings.Contains(body, "--p:#ea580c") || !strings.Contains(body, "--p:#e5e7eb") {
		t.Error("rows do not carry their priority color")
	}
}

func TestStoriesUnknownPriority(t *testing.T) {
	p := samplePage()
	p.Areas[0].Groups[0].Rows[0].Level = -1
	p.Areas[0].Groups[0].Rows[0].Priority = "Urgent"
	body := serveStories(t, pageOf(p), "/shortcut").Body.String()
	if !strings.Contains(body, ">Urgent<") {
		t.Error("an unknown priority must show its text")
	}
}

func TestStoriesStateTone(t *testing.T) {
	for state, want := range map[string]string{"In Progress": "prog", "in review": "rev", "To Do": "gry", "QA": "gry"} {
		if got := stateTone(state); got != want {
			t.Errorf("stateTone(%q) = %q, want %q", state, got, want)
		}
	}
}

func TestStoriesPageError(t *testing.T) {
	p := samplePage()
	p.Errors = []shortcut.Error{{Source: "Priority", Err: "boom"}}
	body := serveStories(t, pageOf(p), "/shortcut").Body.String()
	if strings.Count(body, `class="err"`) != 1 || !strings.Contains(body, "Priority: boom") || !strings.Contains(body, "sc-11") {
		t.Fatal("want one error bar and the other rows")
	}
}

func TestStoriesEscape(t *testing.T) {
	p := samplePage()
	p.Areas[0].Groups[0].Rows[0].Name = "<b>bold</b>"
	body := serveStories(t, pageOf(p), "/shortcut").Body.String()
	if strings.Contains(body, "<b>bold") || !strings.Contains(body, "&lt;b&gt;bold") {
		t.Fatal("story name is not escaped")
	}
}

func TestStoriesNotConfigured(t *testing.T) {
	if rec := serveStories(t, nil, "/shortcut"); rec.Code != http.StatusNotFound {
		t.Fatalf("no stories: status %d, want 404", rec.Code)
	}
	if body := serveStories(t, nil, "/").Body.String(); strings.Contains(body, `href="/shortcut"`) {
		t.Fatal("no stories: home page links to /shortcut")
	}
	if body := serveStories(t, pageOf(samplePage()), "/").Body.String(); !strings.Contains(body, `href="/shortcut"`) {
		t.Fatal("home page does not link to /shortcut")
	}
}

// On a narrow screen, the title must keep its space: the epic and owner
// columns go away.
func TestStoriesNarrow(t *testing.T) {
	i := strings.Index(storiesHTML, "@media (max-width: 900px)")
	if i < 0 {
		t.Fatal("no narrow-screen rule")
	}
	rule, _, _ := strings.Cut(storiesHTML[i:], "\n  }")
	for _, want := range []string{".epic", ".others", "display: none", "minmax(120px, 1fr)"} {
		if !strings.Contains(rule, want) {
			t.Errorf("narrow-screen rule does not contain %q", want)
		}
	}
}
