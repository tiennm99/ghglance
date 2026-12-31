// Package github fetches profile data from the GitHub GraphQL API.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	apiBase  = "https://api.github.com"
	endpoint = apiBase + "/graphql"
)

// Client issues authenticated GraphQL requests, plus the odd REST call for
// data GraphQL does not expose.
type Client struct {
	token string
	http  *http.Client
	// warnf receives non-fatal notices (rate-limit sleeps, API ceilings).
	// Nil discards them; Collect points it at CollectConfig.Warnf.
	warnf func(format string, args ...any)
	// sleep waits out a rate limit or a transient-failure backoff; nil
	// means a real, ctx-aware wait.
	sleep func(ctx context.Context, d time.Duration) error
	// now reads the clock that bounds the last-year window; nil means
	// time.Now. Tests pin it so fixed fixture years stay inside the window.
	now func() time.Time
	// serialFetch turns off both request-saving paths (batched history and
	// calendar-only old years), so a test can compare them with the
	// one-page-per-request fetch on live data.
	serialFetch bool
	// historyBatch is how many repos' history pages one request carries;
	// 0 means defaultHistoryBatch and 1 the one-repo-per-request walk.
	historyBatch int
	// stats counts the requests sent; shared by copies of the client, so
	// Collect's private copy still reports to the caller. Nil counts nothing.
	stats *Stats
}

// clock returns the client's current time.
func (c *Client) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// NewClient returns a client authenticated with the given token. GitHub's
// GraphQL API refuses requests without one.
func NewClient(token string) *Client {
	return &Client{
		token: token,
		http:  &http.Client{Timeout: 30 * time.Second},
		stats: &Stats{},
	}
}

// warn reports a non-fatal notice through warnf, if one is set.
func (c *Client) warn(format string, args ...any) {
	if c.warnf != nil {
		c.warnf(format, args...)
	}
}

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type gqlError struct {
	Message string  `json:"message"`
	Type    string  `json:"type,omitempty"`
	Path    gqlPath `json:"path,omitempty"`
}

// gqlPath is where in the response an error happened. GraphQL mixes field
// names and list indexes in it, so each element is kept as text.
type gqlPath []string

func (p *gqlPath) UnmarshalJSON(b []byte) error {
	var raw []any
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*p = nil
	for _, x := range raw {
		*p = append(*p, fmt.Sprint(x))
	}
	return nil
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors,omitempty"`
}

// maxRateLimitSleep caps how long we're willing to wait for a rate-limit
// reset before giving up — a 1-hour reset window is better handled by the
// caller (reschedule the Action) than by sleeping through it.
const maxRateLimitSleep = 5 * time.Minute

// query runs a GraphQL query and unmarshals the `data` field into out.
// Respects ctx deadlines so pagination loops can abort early when the
// caller's overall budget expires. On a rate limit (HTTP 429, a 403 primary
// or secondary limit, or a GraphQL RATE_LIMITED error) it waits once for
// Retry-After / X-RateLimit-Reset and retries, unless that wait exceeds
// maxRateLimitSleep, in which case it fails at once.
func (c *Client) query(ctx context.Context, q string, vars map[string]any, out any) error {
	_, err := c.queryHeader(ctx, q, vars, out)
	return err
}

// queryHeader is query that also returns the successful response's headers.
func (c *Client) queryHeader(ctx context.Context, q string, vars map[string]any, out any) (http.Header, error) {
	h, data, errs, err := c.exchange(ctx, q, vars, maxTransientAttempts)
	if err != nil {
		return nil, err
	}
	if len(errs) > 0 {
		return nil, &GraphQLError{Errors: errs}
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
	}
	return h, nil
}

// queryPartial runs a query once, with no resend after a transient failure,
// and returns its data together with any GraphQL errors, so a caller that
// batched several lookups into one query can tell which of them failed.
// Rate limits are still waited out as in query.
func (c *Client) queryPartial(ctx context.Context, q string, vars map[string]any) (json.RawMessage, []gqlError, error) {
	_, data, errs, err := c.exchange(ctx, q, vars, 1)
	if err == nil && graphQLRateLimited(errs) {
		err = &rateLimitError{(&GraphQLError{Errors: errs}).Error()}
	}
	return data, errs, err
}

// rateLimitError is a rate limit the client does not wait out, because the
// reset is too far away or one wait did not lift it. Callers that split a
// failed batch must stop on it: smaller requests only add to the traffic
// GitHub is limiting.
type rateLimitError struct{ msg string }

func (e *rateLimitError) Error() string { return e.msg }

func isRateLimitError(err error) bool {
	var rl *rateLimitError
	return errors.As(err, &rl)
}

// exchange posts a GraphQL query, sending it up to attempts times after
// transient failures and waiting out one rate limit, and returns the
// response's headers, data and GraphQL errors.
func (c *Client) exchange(ctx context.Context, q string, vars map[string]any, attempts int) (http.Header, json.RawMessage, []gqlError, error) {
	body, err := json.Marshal(gqlRequest{Query: q, Variables: vars})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("marshal request: %w", err)
	}

	for attempt := 0; attempt < 2; attempt++ {
		resp, raw, err := c.do(ctx, attempts, graphQLServerFault, func() (*http.Request, error) {
			req, err := c.newRequest(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Content-Type", "application/json")
			return req, nil
		})
		if err != nil {
			return nil, nil, nil, err
		}

		if rateLimited(resp, raw) && attempt == 0 {
			if err := c.waitRateLimit(ctx, resp, fmt.Sprintf("http %d", resp.StatusCode)); err != nil {
				return nil, nil, nil, err
			}
			continue
		}
		if resp.StatusCode >= 400 {
			msg := fmt.Sprintf("http %d: %s", resp.StatusCode, truncate(raw, 500))
			if rateLimited(resp, raw) {
				return nil, nil, nil, &rateLimitError{msg}
			}
			return nil, nil, nil, errors.New(msg)
		}

		var r gqlResponse
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, nil, nil, fmt.Errorf("decode body: %w", err)
		}
		if graphQLRateLimited(r.Errors) && attempt == 0 {
			if err := c.waitRateLimit(ctx, resp, "graphql"); err != nil {
				return nil, nil, nil, err
			}
			continue
		}
		return resp.Header, r.Data, r.Errors, nil
	}
	return nil, nil, nil, fmt.Errorf("http: exceeded retry attempts")
}

// GraphQLError is a response whose errors list was not empty. It keeps each
// error's type and path so callers can tell a missing repository from a
// failure that should stop the run.
type GraphQLError struct {
	Errors []gqlError
}

// Error joins the messages. Run logs may be public, so the org or repo that a
// message refuses or misses is masked: it can be a membership the user hides.
func (e *GraphQLError) Error() string {
	msgs := make([]string, 0, len(e.Errors))
	for _, x := range e.Errors {
		msg := x.Message
		if x.Type == "FORBIDDEN" || x.Type == "NOT_FOUND" && len(x.Path) > 0 && x.Path[0] != "user" {
			msg = quotedName.ReplaceAllString(msg, "(hidden)")
		}
		msgs = append(msgs, msg)
	}
	return "graphql: " + strings.Join(msgs, "; ")
}

// quotedName matches an owner or owner/repo the way GitHub's messages quote
// one: in backticks or single quotes.
var quotedName = regexp.MustCompile("`[\\w.-]+(?:/[\\w.-]+)?`|'[\\w.-]+(?:/[\\w.-]+)?'")

// repositoryNotFound reports whether err is a GraphQL error made only of
// NOT_FOUND errors on the top-level repository field: the repo was deleted,
// renamed away or never existed, so skipping it loses nothing.
func repositoryNotFound(err error) bool {
	var gerr *GraphQLError
	if !errors.As(err, &gerr) || len(gerr.Errors) == 0 {
		return false
	}
	for _, e := range gerr.Errors {
		if e.Type != "NOT_FOUND" || len(e.Path) == 0 || e.Path[0] != "repository" {
			return false
		}
	}
	return true
}

// maxTransientAttempts bounds how often one request is sent when GitHub
// answers 500, 502, 503 or 504 (it returns the last ones for queries that run
// past its time limit) or reports a server fault inside a 200, the connection
// fails, or a success arrives cut short. Queries only read, so a resend is
// safe.
const maxTransientAttempts = 3

// transientBackoff is the wait before the nth resend (n from 1).
func transientBackoff(n int) time.Duration {
	return time.Duration(n) * 2 * time.Second
}

// do sends the request that build makes and reads its body, resending it
// after a transient failure up to attempts times in all. Rate limits are not
// transient here: the callers wait those out themselves. fault, when set,
// reports a transient failure that a 200 carries in its body; the last attempt
// returns such a body as it is, so the caller reports its errors.
func (c *Client) do(ctx context.Context, attempts int, fault func(raw []byte) error, build func() (*http.Request, error)) (*http.Response, []byte, error) {
	var lastErr error
	for attempt := 1; ; attempt++ {
		req, err := build()
		if err != nil {
			return nil, nil, err
		}
		c.stats.request()
		resp, err := c.http.Do(req)
		if err == nil {
			raw, rerr := io.ReadAll(resp.Body)
			_ = resp.Body.Close() // fully read already; a close error loses nothing
			switch {
			case rerr != nil:
				err = fmt.Errorf("read body: %w", rerr)
			case transientStatus(resp.StatusCode):
				err = fmt.Errorf("http %d: %s", resp.StatusCode, truncate(raw, 200))
			case resp.StatusCode < 300 && !json.Valid(raw):
				// A success whose body is cut short: the connection dropped
				// mid-reply, so it is as transient as a dropped connection.
				err = fmt.Errorf("http %d: body is not complete JSON (%d bytes)", resp.StatusCode, len(raw))
			case attempt < attempts && fault != nil && fault(raw) != nil:
				err = fault(raw)
			default:
				c.stats.observe(resp.Header)
				return resp, raw, nil
			}
		} else {
			err = fmt.Errorf("http: %w", err)
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if attempt >= attempts {
			return nil, nil, lastErr
		}
		wait := transientBackoff(attempt)
		c.warn("transient failure (%v), retrying in %s", lastErr, wait)
		if err := c.sleepFor(ctx, wait); err != nil {
			return nil, nil, err
		}
	}
}

// transientStatus reports whether a status is one GitHub may clear on a
// resend: an internal error, a gateway error or a timeout on its side.
func transientStatus(code int) bool {
	switch code {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// serverFaultMessage starts the error GitHub puts inside an HTTP 200 when a
// query fails on its side, for no fault of the query.
const serverFaultMessage = "Something went wrong while executing your query"

// graphQLServerFault returns an error when raw is a GraphQL reply whose errors
// are all server faults.
func graphQLServerFault(raw []byte) error {
	if !bytes.Contains(raw, []byte(serverFaultMessage)) {
		return nil
	}
	var r struct {
		Errors []gqlError `json:"errors"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || len(r.Errors) == 0 {
		return nil
	}
	for _, e := range r.Errors {
		if (e.Type != "" && e.Type != "INTERNAL") || !strings.HasPrefix(e.Message, serverFaultMessage) {
			return nil
		}
	}
	return errors.New("graphql: " + serverFaultMessage)
}

// sleepFor waits d through the client's sleep hook, or for real.
func (c *Client) sleepFor(ctx context.Context, d time.Duration) error {
	if c.sleep != nil {
		return c.sleep(ctx, d)
	}
	return sleepCtx(ctx, d)
}

// newRequest builds an API request carrying the client's User-Agent and token.
func (c *Client) newRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("User-Agent", "ghglance")
	if c.token != "" {
		req.Header.Set("Authorization", "bearer "+c.token)
	}
	return req, nil
}

// restGet runs a REST GET on path (relative to the API root, query string
// included) and unmarshals the JSON body into out. A rate limit is handled as
// in query: one wait within maxRateLimitSleep, then one retry.
func (c *Client) restGet(ctx context.Context, path string, out any) error {
	for attempt := 0; attempt < 2; attempt++ {
		resp, raw, err := c.do(ctx, maxTransientAttempts, nil, func() (*http.Request, error) {
			req, err := c.newRequest(ctx, http.MethodGet, apiBase+path, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Accept", "application/vnd.github+json")
			return req, nil
		})
		if err != nil {
			return err
		}

		if rateLimited(resp, raw) && attempt == 0 {
			if err := c.waitRateLimit(ctx, resp, fmt.Sprintf("http %d", resp.StatusCode)); err != nil {
				return err
			}
			continue
		}
		if resp.StatusCode >= 400 {
			return fmt.Errorf("http %d: %s", resp.StatusCode, truncate(raw, 500))
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode body: %w", err)
		}
		return nil
	}
	return fmt.Errorf("http: exceeded retry attempts")
}

// waitRateLimit sleeps until the rate limit signalled by resp should have
// lifted, or fails at once when that is further away than maxRateLimitSleep.
// source prefixes the error so the message says which signal tripped.
func (c *Client) waitRateLimit(ctx context.Context, resp *http.Response, source string) error {
	wait := rateLimitWait(resp)
	if wait > maxRateLimitSleep {
		return &rateLimitError{fmt.Sprintf("%s: rate limit resets in %s (>%s max wait)", source, wait.Round(time.Second), maxRateLimitSleep)}
	}
	c.warn("rate-limited, sleeping %s before retry", wait.Round(time.Second))
	return c.sleepFor(ctx, wait)
}

// sleepCtx waits for d or until ctx ends, whichever comes first.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// rateLimited reports whether an HTTP response is a GitHub rate-limit hit:
// a 429, a primary-limit 403 (X-RateLimit-Remaining is 0), or a
// secondary-limit 403, which keeps Remaining above 0 but carries Retry-After
// or says "secondary rate limit" in its body.
func rateLimited(resp *http.Response, body []byte) bool {
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		return true
	case http.StatusForbidden:
		return resp.Header.Get("X-RateLimit-Remaining") == "0" ||
			resp.Header.Get("Retry-After") != "" ||
			bytes.Contains(bytes.ToLower(body), []byte("secondary rate limit"))
	}
	return false
}

// graphQLRateLimited reports whether a GraphQL error list includes GitHub's
// RATE_LIMITED type, which the API returns inside an HTTP 200 once the point
// budget runs out.
func graphQLRateLimited(errs []gqlError) bool {
	for _, e := range errs {
		if e.Type == "RATE_LIMITED" {
			return true
		}
	}
	return false
}

// rateLimitWait derives a sleep duration from response headers, in GitHub's
// documented order: Retry-After first; X-RateLimit-Reset only when
// X-RateLimit-Remaining is 0, because GitHub sends Reset on every response and
// for a secondary limit it points at the end of the unrelated hourly window;
// otherwise a 60s floor. The result is not capped, so the caller can refuse a
// reset that is too far away instead of sleeping part of the way and retrying
// while still limited.
func rateLimitWait(resp *http.Response) time.Duration {
	if v := resp.Header.Get("Retry-After"); v != "" {
		if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	if v := resp.Header.Get("X-RateLimit-Reset"); v != "" && resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if ts, err := strconv.ParseInt(v, 10, 64); err == nil {
			wait := time.Until(time.Unix(ts, 0))
			if wait > 0 {
				return wait + time.Second // +1s buffer
			}
		}
	}
	return 60 * time.Second
}

// truncate shortens b to at most n bytes, backing up to the last valid UTF-8
// rune boundary so the result is always well-formed.
func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(b[cut]) {
		cut--
	}
	return string(b[:cut]) + "…"
}
