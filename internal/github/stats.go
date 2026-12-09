package github

import (
	"net/http"
	"strconv"
	"sync"
)

// Stats counts the API requests a client sent and keeps the last rate-limit
// reading GitHub returned, for a one-line summary at the end of a run.
type Stats struct {
	mu        sync.Mutex
	requests  int
	limit     int
	used      int
	resource  string
	haveLimit bool
}

// StatsSnapshot is a copy of Stats safe to read after the run.
type StatsSnapshot struct {
	// Requests is every request sent, resends included.
	Requests int
	// RateLimitUsed and RateLimit are the last X-RateLimit-Used and
	// X-RateLimit-Limit seen, for RateLimitResource (graphql or core);
	// HaveRateLimit is false when no response carried them.
	RateLimitUsed     int
	RateLimit         int
	RateLimitResource string
	HaveRateLimit     bool
}

func (s *Stats) request() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.requests++
	s.mu.Unlock()
}

// observe records the rate-limit headers of a GraphQL response. REST calls
// draw on another budget, so their readings are ignored when a GraphQL one
// exists.
func (s *Stats) observe(h http.Header) {
	if s == nil {
		return
	}
	used, err1 := strconv.Atoi(h.Get("X-RateLimit-Used"))
	limit, err2 := strconv.Atoi(h.Get("X-RateLimit-Limit"))
	if err1 != nil || err2 != nil {
		return
	}
	resource := h.Get("X-RateLimit-Resource")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.haveLimit && s.resource == "graphql" && resource != "graphql" {
		return
	}
	s.used, s.limit, s.resource, s.haveLimit = used, limit, resource, true
}

// Stats returns what the client has counted so far.
func (c *Client) Stats() StatsSnapshot {
	s := c.stats
	if s == nil {
		return StatsSnapshot{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return StatsSnapshot{
		Requests:          s.requests,
		RateLimitUsed:     s.used,
		RateLimit:         s.limit,
		RateLimitResource: s.resource,
		HaveRateLimit:     s.haveLimit,
	}
}
