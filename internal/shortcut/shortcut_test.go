package shortcut

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/nono/rook/internal/config"
)

var (
	t0    = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	prios = []string{"Highest", "High", "Medium", "Low", "Lowest"}
)

// st gives a story with a state and a priority ("" for none), updated at t0.
func st(id int, state, prio string) Story {
	s := Story{ID: id, Name: "story", State: state, Fields: map[string]string{}, UpdatedAt: t0}
	if prio != "" {
		s.Fields["Priority"] = prio
	}
	return s
}

func ids(a Area) []int {
	var out []int
	for _, g := range a.Groups {
		for _, r := range g.Rows {
			out = append(out, r.ID)
		}
	}
	return out
}

func build(areas []config.Area, results ...Result) []Area {
	return Build(areas, results, "Priority", prios, "example-user")
}

func ok(stories ...Story) Result { return Result{Stories: stories} }

func TestBuildFirstMatch(t *testing.T) {
	areas := []config.Area{{Name: "A", Query: "qa"}, {Name: "B", Query: "qb"}}
	got := build(areas, ok(st(1, "To Do", "")), ok(st(1, "To Do", ""), st(2, "To Do", "")))
	if !reflect.DeepEqual(ids(got[0]), []int{1}) || !reflect.DeepEqual(ids(got[1]), []int{2}) {
		t.Fatalf("A = %v, B = %v; want [1], [2]", ids(got[0]), ids(got[1]))
	}
	if got[1].Count != 1 || got[0].Name != "A" || got[1].Hint != "qb" {
		t.Fatalf("B = %+v", got[1])
	}
}

func TestBuildHasMissing(t *testing.T) {
	ta := st(3, "To Do", "High")
	ta.Fields["Technical Area"] = "Back end"
	areas := []config.Area{{Name: "A", Has: []string{"Priority"}, Missing: []string{"Technical Area"}}}
	got := build(areas, ok(st(1, "To Do", ""), st(2, "To Do", "Low"), ta))
	if !reflect.DeepEqual(ids(got[0]), []int{2}) {
		t.Fatalf("got %v, want [2]", ids(got[0]))
	}
}

func TestBuildSortPriority(t *testing.T) {
	areas := []config.Area{{Name: "A", Sort: []string{"priority"}}}
	got := build(areas, ok(st(1, "To Do", "Low"), st(2, "To Do", ""), st(3, "To Do", "Highest"), st(4, "To Do", "High")))
	if !reflect.DeepEqual(ids(got[0]), []int{3, 4, 1, 2}) {
		t.Fatalf("got %v, want [3 4 1 2]", ids(got[0]))
	}
	var levels []int
	for _, r := range got[0].Groups[0].Rows {
		levels = append(levels, r.Level)
	}
	if !reflect.DeepEqual(levels, []int{0, 1, 3, -1}) {
		t.Fatalf("levels = %v", levels)
	}
}

func TestBuildTieBreak(t *testing.T) {
	old, newer, same := st(1, "To Do", "High"), st(2, "To Do", "High"), st(3, "To Do", "High")
	newer.UpdatedAt = t0.Add(time.Hour)
	same.ID = 0
	areas := []config.Area{{Name: "A", Sort: []string{"priority"}}}
	got := build(areas, ok(old, newer, same))
	if !reflect.DeepEqual(ids(got[0]), []int{2, 0, 1}) {
		t.Fatalf("got %v, want [2 0 1]", ids(got[0]))
	}
}

func TestBuildSortState(t *testing.T) {
	areas := []config.Area{{Name: "A", States: []string{"In Progress", "In Review", "QA"}, Sort: []string{"state", "priority"}}}
	got := build(areas, ok(st(1, "In Review", "Low"), st(2, "In Progress", "Low"), st(3, "In Review", "High"), st(4, "In Progress", "Highest")))
	g := got[0].Groups
	if len(g) != 2 || g[0].State != "In Progress" || g[1].State != "In Review" {
		t.Fatalf("groups = %+v", g)
	}
	if !reflect.DeepEqual(ids(got[0]), []int{4, 2, 3, 1}) || got[0].Count != 4 {
		t.Fatalf("got %v, count %d", ids(got[0]), got[0].Count)
	}
}

func TestBuildNoStateGroups(t *testing.T) {
	areas := []config.Area{{Name: "A", Sort: []string{"priority"}}, {Name: "B", States: []string{"To Do"}, Sort: []string{"state"}}}
	got := build(areas, ok(st(1, "To Do", "")), ok())
	if len(got[0].Groups) != 1 || got[0].Groups[0].State != "" {
		t.Fatalf("A groups = %+v", got[0].Groups)
	}
	if len(got[1].Groups) != 1 || len(got[1].Groups[0].Rows) != 0 || got[1].Count != 0 {
		t.Fatalf("B = %+v", got[1])
	}
}

// The search index lags: a "To Do" search can give a story now in progress.
func TestBuildStaleState(t *testing.T) {
	areas := []config.Area{{Name: "A", States: []string{"To Do"}}, {Name: "B"}}
	moved := st(1, "In Progress", "")
	got := build(areas, ok(moved), ok(moved))
	if len(ids(got[0])) != 0 || !reflect.DeepEqual(ids(got[1]), []int{1}) {
		t.Fatalf("A = %v, B = %v", ids(got[0]), ids(got[1]))
	}
}

func TestBuildStateCase(t *testing.T) {
	areas := []config.Area{{Name: "A", States: []string{"To do"}, Sort: []string{"state"}}}
	got := build(areas, ok(st(1, "To Do", "")))
	if !reflect.DeepEqual(ids(got[0]), []int{1}) || got[0].Groups[0].State != "To do" {
		t.Fatalf("got %+v", got[0])
	}
}

func TestBuildUnknownPriority(t *testing.T) {
	areas := []config.Area{{Name: "A", Sort: []string{"priority"}}}
	got := build(areas, ok(st(1, "To Do", "Urgent"), st(2, "To Do", "Lowest")))
	rows := got[0].Groups[0].Rows
	if rows[0].ID != 2 || rows[1].Level != -1 || rows[1].Priority != "Urgent" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestBuildErrorArea(t *testing.T) {
	areas := []config.Area{{Name: "A"}, {Name: "B"}}
	got := build(areas, Result{Stories: []Story{st(1, "To Do", "")}, Err: errors.New("boom")}, ok(st(1, "To Do", "")))
	if len(ids(got[0])) != 0 || !reflect.DeepEqual(ids(got[1]), []int{1}) {
		t.Fatalf("A = %v, B = %v", ids(got[0]), ids(got[1]))
	}
}

func TestBuildOthers(t *testing.T) {
	s := st(1, "To Do", "")
	s.Owners = []string{"example-user", "johndoe"}
	areas := []config.Area{{Name: "A"}}
	if got := Build(areas, []Result{ok(s)}, "Priority", prios, "example-user"); !reflect.DeepEqual(got[0].Groups[0].Rows[0].Others, []string{"johndoe"}) {
		t.Fatalf("Others = %v", got[0].Groups[0].Rows[0].Others)
	}
	if got := Build(areas, []Result{ok(s)}, "Priority", prios, ""); len(got[0].Groups[0].Rows[0].Others) != 2 {
		t.Fatalf("Others = %v", got[0].Groups[0].Rows[0].Others)
	}
}

// Sub-headers need "state" as the first sort key.
func TestBuildStateSecond(t *testing.T) {
	areas := []config.Area{{Name: "A", States: []string{"In Progress", "In Review"}, Sort: []string{"priority", "state"}}}
	got := build(areas, ok(st(1, "In Review", "High"), st(2, "In Progress", "Low"), st(3, "In Review", "Low")))
	if len(got[0].Groups) != 1 || got[0].Groups[0].State != "" {
		t.Fatalf("groups = %+v, want one group", got[0].Groups)
	}
	if !reflect.DeepEqual(ids(got[0]), []int{1, 2, 3}) {
		t.Fatalf("got %v, want [1 2 3]", ids(got[0]))
	}
}
