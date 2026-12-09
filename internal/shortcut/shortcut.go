// Package shortcut reads Shortcut stories with scut and sorts them into the
// areas of the config. The "Stories" section of the README is its spec.
package shortcut

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nono/rook/internal/config"
)

// Story is one story from a Shortcut search.
type Story struct {
	ID        int
	Name      string
	URL       string
	Type      string
	State     string
	Epic      string
	Owners    []string
	Fields    map[string]string
	UpdatedAt time.Time
	Blocked   bool // a blocker story is not done
}

// Row is a story of an area, with its priority.
type Row struct {
	Story
	Priority string   // value of the priority field, "" for none
	Level    int      // index of Priority in the field values, -1 for none or unknown
	Others   []string // Owners without me
}

// Group holds the rows of one state, or all the rows of an area when State is
// "".
type Group struct {
	State string
	Rows  []Row
}

// Area is one area of the page.
type Area struct {
	Name   string
	Hint   string
	Count  int
	Groups []Group
}

// Result is what the searches of one area gave.
type Result struct {
	Stories []Story
	Err     error
}

// Build sorts the stories into the areas. results[i] holds the stories of
// areas[i]. A story goes into the first area that matches. priorities gives
// the values of the priority field, highest first. Others holds the owners
// without me.
func Build(areas []config.Area, results []Result, priorityField string, priorities []string, me string) []Area {
	taken := map[int]bool{}
	out := make([]Area, len(areas))
	for i, a := range areas {
		var rows []Row
		if results[i].Err == nil {
			for _, s := range results[i].Stories {
				if taken[s.ID] || !matches(a, s) {
					continue
				}
				taken[s.ID] = true
				rows = append(rows, row(s, priorityField, priorities, me))
			}
		}
		slices.SortStableFunc(rows, func(x, y Row) int { return compare(a, x, y) })
		out[i] = Area{Name: a.Name, Hint: a.Query, Count: len(rows), Groups: groups(a, rows)}
	}
	return out
}

func matches(a config.Area, s Story) bool {
	if len(a.States) > 0 && stateIndex(a, s.State) < 0 {
		return false
	}
	for _, f := range a.Has {
		if s.Fields[f] == "" {
			return false
		}
	}
	for _, f := range a.Missing {
		if s.Fields[f] != "" {
			return false
		}
	}
	return true
}

func stateIndex(a config.Area, state string) int {
	return slices.IndexFunc(a.States, func(x string) bool { return strings.EqualFold(x, state) })
}

func row(s Story, priorityField string, priorities []string, me string) Row {
	p := s.Fields[priorityField]
	level := -1
	if p != "" {
		level = slices.Index(priorities, p)
	}
	var others []string
	for _, o := range s.Owners {
		if o != me {
			others = append(others, o)
		}
	}
	return Row{Story: s, Priority: p, Level: level, Others: others}
}

// compare orders by the sort keys of a, then the most recent update first,
// then the lower ID first.
func compare(a config.Area, x, y Row) int {
	for _, k := range a.Sort {
		var c int
		switch k {
		case config.SortPriority:
			c = cmp.Compare(levelKey(x.Level), levelKey(y.Level))
		case config.SortState:
			c = cmp.Compare(stateIndex(a, x.State), stateIndex(a, y.State))
		}
		if c != 0 {
			return c
		}
	}
	if c := y.UpdatedAt.Compare(x.UpdatedAt); c != 0 {
		return c
	}
	return cmp.Compare(x.ID, y.ID)
}

// levelKey puts the stories with no known priority last.
func levelKey(level int) int {
	if level < 0 {
		return math.MaxInt
	}
	return level
}

// groups gives one group for each state with rows, in the order of States,
// when the first sort key is "state". Else it gives one group with all rows.
func groups(a config.Area, rows []Row) []Group {
	if len(a.Sort) == 0 || a.Sort[0] != config.SortState {
		return []Group{{Rows: rows}}
	}
	var out []Group
	for i, state := range a.States {
		var g []Row
		for _, r := range rows {
			if stateIndex(a, r.State) == i {
				g = append(g, r)
			}
		}
		if len(g) > 0 {
			out = append(out, Group{State: state, Rows: g})
		}
	}
	return out
}
