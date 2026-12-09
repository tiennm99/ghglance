package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeCall is one request the fake received. A REST GET carries no query
// document, so Query holds "GET " and the path with its query string.
type fakeCall struct {
	Query string
	Vars  map[string]any
	// Batched is set on the serial-shaped calls the fake derives from one
	// slot of a batched history query, so a handler can fail only batches.
	Batched bool
}

// str returns a string variable, or "" when it is absent.
func (c fakeCall) str(name string) string {
	s, _ := c.Vars[name].(string)
	return s
}

// fakeReply is the HTTP response the fake sends back. A zero Status means 200.
type fakeReply struct {
	Status int
	Header http.Header
	Body   string
}

// dataReply wraps data in a GraphQL {"data": ...} envelope.
func dataReply(t *testing.T, data any) fakeReply {
	t.Helper()
	b, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		t.Fatalf("marshal fake reply: %v", err)
	}
	return fakeReply{Body: string(b)}
}

// fakeGitHub stands in for the API: it decodes each request,
// asks handle for the reply, and records the calls and rate-limit sleeps.
type fakeGitHub struct {
	t      *testing.T
	handle func(fakeCall) fakeReply

	mu     sync.Mutex
	calls  []fakeCall
	sleeps []time.Duration
}

// newFakeClient returns a client wired to a fakeGitHub. Rate-limit sleeps are
// recorded instead of waited out, so tests run instantly.
func newFakeClient(t *testing.T, handle func(fakeCall) fakeReply) (*Client, *fakeGitHub) {
	t.Helper()
	f := &fakeGitHub{t: t, handle: handle}
	c := NewClient("test-token")
	c.http = &http.Client{Transport: f}
	c.sleep = func(ctx context.Context, d time.Duration) error {
		f.mu.Lock()
		f.sleeps = append(f.sleeps, d)
		f.mu.Unlock()
		return ctx.Err()
	}
	return c, f
}

// RoundTrip implements http.RoundTripper.
func (f *fakeGitHub) RoundTrip(req *http.Request) (*http.Response, error) {
	var call fakeCall
	if req.Method == http.MethodGet {
		call.Query = "GET " + req.URL.RequestURI()
	} else {
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		var gr gqlRequest
		if err := json.Unmarshal(raw, &gr); err != nil {
			f.t.Errorf("fake GitHub: undecodable request body %q: %v", raw, err)
		}
		call = fakeCall{Query: gr.Query, Vars: gr.Variables}
	}
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()

	var reply fakeReply
	if k := batchSlots(call); k > 0 {
		if call.Query != historyBatchQuery(k) {
			f.t.Errorf("fake GitHub: batched history query for %d slots does not match historyBatchQuery", k)
		}
		reply = f.answerBatch(call, k)
	} else {
		reply = f.handle(call)
	}
	status := reply.Status
	if status == 0 {
		status = http.StatusOK
	}
	header := reply.Header
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{
		StatusCode: status,
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(reply.Body)),
		Request:    req,
	}, nil
}

// batchSlots returns how many repos a batched history query asks for, or 0
// for any other query.
func batchSlots(call fakeCall) int {
	if !strings.HasPrefix(call.Query, "query($userId: ID!, $o0:") {
		return 0
	}
	k := 0
	for {
		if _, ok := call.Vars[fmt.Sprintf("o%d", k)]; !ok {
			return k
		}
		k++
	}
}

// answerBatch answers a batched history query from the same handler that
// answers commitHistoryQuery, slot by slot, so one dataset serves both
// shapes. A slot answered with an HTTP error fails the whole batch, as a
// timeout would; a slot's GraphQL errors move to its alias.
func (f *fakeGitHub) answerBatch(call fakeCall, k int) fakeReply {
	data := map[string]json.RawMessage{}
	var errs []map[string]any
	for i := 0; i < k; i++ {
		vars := map[string]any{
			"owner":  call.Vars[fmt.Sprintf("o%d", i)],
			"repo":   call.Vars[fmt.Sprintf("n%d", i)],
			"userId": call.Vars["userId"],
		}
		if c := call.Vars[fmt.Sprintf("c%d", i)]; c != nil {
			vars["after"] = c
		}
		r := f.handle(fakeCall{Query: commitHistoryQuery, Vars: vars, Batched: true})
		if r.Status >= 400 {
			return r
		}
		var body struct {
			Data   map[string]json.RawMessage `json:"data"`
			Errors []map[string]any           `json:"errors"`
		}
		if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
			f.t.Errorf("fake GitHub: undecodable slot reply %q: %v", r.Body, err)
		}
		alias := fmt.Sprintf("r%d", i)
		repo, ok := body.Data["repository"]
		if !ok {
			repo = json.RawMessage("null")
		}
		data[alias] = repo
		for _, e := range body.Errors {
			if p, ok := e["path"].([]any); ok && len(p) > 0 && p[0] == "repository" {
				e["path"] = append([]any{alias}, p[1:]...)
			}
			errs = append(errs, e)
		}
	}
	out := map[string]any{"data": data}
	if len(errs) > 0 {
		out["errors"] = errs
	}
	b, err := json.Marshal(out)
	if err != nil {
		f.t.Fatalf("marshal fake batch reply: %v", err)
	}
	return fakeReply{Body: string(b)}
}

// callsFor returns the recorded calls that ran the given query.
func (f *fakeGitHub) callsFor(query string) []fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeCall
	for _, c := range f.calls {
		if c.Query == query {
			out = append(out, c)
		}
	}
	return out
}

// repoJSON builds a repository node as the GraphQL API returns it.
func repoJSON(owner, name, lang string, bytes int64) map[string]any {
	r := map[string]any{
		"name":      name,
		"owner":     map[string]any{"login": owner},
		"isPrivate": false,
		"isFork":    false,
		"languages": map[string]any{"edges": []any{}},
	}
	if lang != "" {
		r["primaryLanguage"] = map[string]any{"name": lang, "color": "#" + lang}
		r["languages"] = map[string]any{"edges": []any{
			map[string]any{"size": bytes, "node": map[string]any{"name": lang, "color": "#" + lang}},
		}}
	}
	return r
}

// orgsReply answers orgsQuery with the given member orgs.
func orgsReply(t *testing.T, logins ...string) fakeReply {
	t.Helper()
	nodes := make([]any, len(logins))
	for i, l := range logins {
		nodes[i] = map[string]any{"login": l}
	}
	return dataReply(t, map[string]any{"user": map[string]any{
		"organizations": map[string]any{"nodes": nodes},
	}})
}

// publicOrgsReply answers the REST list of a user's public orgs.
func publicOrgsReply(t *testing.T, logins ...string) fakeReply {
	t.Helper()
	orgs := make([]map[string]any, len(logins))
	for i, l := range logins {
		orgs[i] = map[string]any{"login": l}
	}
	b, err := json.Marshal(orgs)
	if err != nil {
		t.Fatalf("marshal fake reply: %v", err)
	}
	return fakeReply{Body: string(b)}
}
