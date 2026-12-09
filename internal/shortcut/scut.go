package shortcut

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/nono/rook/internal/config"
)

// searchFields are the story fields that rook asks scut for.
const searchFields = "id,name,app_url,story_type,workflow_state,epic,owners,fields,updated_at,blocked"

// Runner runs scut with args and gives its stdout.
type Runner func(ctx context.Context, args ...string) ([]byte, error)

// Page is the content of the stories page.
type Page struct {
	Areas     []Area
	Errors    []Error
	FetchedAt time.Time
}

// Error is a scut call that failed. Source is the name of the area,
// "priority field" or "whoami".
type Error struct {
	Source string
	Err    string
}

// Client reads the stories of the areas of Cfg with Run.
type Client struct {
	Run Runner
	Cfg config.Shortcut

	mu      sync.Mutex
	me      string     // set after the first whoami that works
	whoamis sync.Mutex // one whoami call at a time
}

// Load runs all the scut calls in parallel and builds the page.
func (c *Client) Load(ctx context.Context, now func() time.Time) Page {
	results := make([]Result, len(c.Cfg.Areas))
	var priorities []string
	var prioErr, meErr error
	c.mu.Lock()
	me := c.me
	c.mu.Unlock()

	var wg sync.WaitGroup
	for i, a := range c.Cfg.Areas {
		wg.Go(func() { results[i] = c.searchArea(ctx, a) })
	}
	wg.Go(func() { priorities, prioErr = c.priorities(ctx) })
	if me == "" {
		wg.Go(func() { me, meErr = c.whoami(ctx) })
	}
	wg.Wait()

	var errs []Error
	for i, r := range results {
		if r.Err != nil {
			errs = append(errs, Error{c.Cfg.Areas[i].Name, r.Err.Error()})
		}
	}
	if prioErr != nil {
		errs = append(errs, Error{"priority field", prioErr.Error()})
	}
	if meErr != nil {
		errs = append(errs, Error{"whoami", meErr.Error()})
	}
	return Page{
		Areas:     Build(c.Cfg.Areas, results, c.Cfg.PriorityField, priorities, me),
		Errors:    errs,
		FetchedAt: now(),
	}
}

// searchArea runs one search for each state of a, or one search with no
// states, and gives the union of the stories.
func (c *Client) searchArea(ctx context.Context, a config.Area) Result {
	queries := []string{a.Query}
	if len(a.States) > 0 {
		queries = queries[:0]
		for _, s := range a.States {
			queries = append(queries, a.Query+` state:"`+s+`"`)
		}
	}
	lists := make([][]Story, len(queries))
	errs := make([]error, len(queries))
	var wg sync.WaitGroup
	for i, q := range queries {
		wg.Go(func() { lists[i], errs[i] = c.search(ctx, q) })
	}
	wg.Wait()

	// A story can come twice: Build takes the first copy that matches.
	var res Result
	for i, l := range lists {
		if errs[i] != nil {
			return Result{Err: errs[i]}
		}
		res.Stories = append(res.Stories, l...)
	}
	return res
}

type jsonStory struct {
	ID     int                    `json:"id"`
	Name   string                 `json:"name"`
	URL    string                 `json:"app_url"`
	Type   string                 `json:"type"`
	State  struct{ Name string }  `json:"state"`
	Epic   *struct{ Name string } `json:"epic"`
	Owners []struct {
		MentionName string `json:"mention_name"`
	} `json:"owners"`
	Fields    map[string]string `json:"fields"`
	UpdatedAt time.Time         `json:"updated_at"`
	Blocked   bool              `json:"blocked"`
}

func (c *Client) search(ctx context.Context, query string) ([]Story, error) {
	// "--" keeps a query that starts with "-" from being read as a flag.
	out, err := c.Run(ctx, "story", "search", "--limit", "all", "--fields", searchFields, "--", query)
	if err != nil {
		return nil, err
	}
	var list []jsonStory
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	stories := make([]Story, len(list))
	for i, j := range list {
		s := Story{ID: j.ID, Name: j.Name, URL: j.URL, Type: j.Type, State: j.State.Name, Fields: j.Fields, UpdatedAt: j.UpdatedAt, Blocked: j.Blocked}
		if j.Epic != nil {
			s.Epic = j.Epic.Name
		}
		for _, o := range j.Owners {
			if o.MentionName != "" { // null when scut does not know the member
				s.Owners = append(s.Owners, o.MentionName)
			}
		}
		stories[i] = s
	}
	return stories, nil
}

func (c *Client) priorities(ctx context.Context) ([]string, error) {
	out, err := c.Run(ctx, "field", "values", c.Cfg.PriorityField)
	if err != nil {
		return nil, err
	}
	var values []struct{ Name string }
	if err := json.Unmarshal(out, &values); err != nil {
		return nil, err
	}
	names := make([]string, len(values))
	for i, v := range values {
		names[i] = v.Name
	}
	return names, nil
}

// whoami gives my mention name, and keeps it for the next loads. A load that
// waits for the call of another load uses its result.
func (c *Client) whoami(ctx context.Context) (string, error) {
	c.whoamis.Lock()
	defer c.whoamis.Unlock()
	c.mu.Lock()
	me := c.me
	c.mu.Unlock()
	if me != "" {
		return me, nil
	}
	out, err := c.Run(ctx, "whoami")
	if err != nil {
		return "", err
	}
	var w struct {
		MentionName string `json:"mention_name"`
	}
	if err := json.Unmarshal(out, &w); err != nil {
		return "", err
	}
	if w.MentionName == "" {
		return "", errors.New("no mention_name in the output")
	}
	c.mu.Lock()
	c.me = w.MentionName
	c.mu.Unlock()
	return w.MentionName, nil
}
