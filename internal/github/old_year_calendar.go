package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// oldYearsCalendarOnly turns on the calendar-only read of years that end
// before the last-year cutoff: the same quarter windows, without their repo
// lists, many to a request. Setting it to false restores the quarter
// windows for every year.
const oldYearsCalendarOnly = true

// maxYearsPerCalendarRequest bounds the years (four quarter windows each)
// one calendar request carries; a request that fails is halved.
const maxYearsPerCalendarRequest = 8

// yearEnd is the last second of year y, the end of its last quarter window.
func yearEnd(y int) time.Time {
	return time.Date(y+1, time.January, 1, 0, 0, 0, 0, time.UTC).Add(-time.Second)
}

// yearCalendar is one year's commit total, review total and days.
type yearCalendar struct {
	total   int
	reviews int
	days    []DailyContribution
}

// oldYearCalendarQuery reads the commit total, review total and calendar of k
// windows for one user, alias wN for the window $fN..$tN. The windows are the quarters
// the quarter loop would ask for: GitHub's day counts depend on the window
// asked (a whole-year window moves a few contributions between days), so
// only the same windows give the same days.
func oldYearCalendarQuery(k int) string {
	var b strings.Builder
	b.WriteString("query($login: String!")
	for i := 0; i < k; i++ {
		fmt.Fprintf(&b, ", $f%d: DateTime!, $t%d: DateTime!", i, i)
	}
	b.WriteString(") {\n  user(login: $login) {")
	for i := 0; i < k; i++ {
		fmt.Fprintf(&b, `
    w%d: contributionsCollection(from: $f%d, to: $t%d) {
      totalCommitContributions
      totalPullRequestReviewContributions
      contributionCalendar { weeks { contributionDays { contributionCount date } } }
    }`, i, i, i)
	}
	b.WriteString("\n  }\n}")
	return b.String()
}

// newYearCalendarCache returns an empty cache for one all-time fetch of
// login's old years, given in ascending order.
func newYearCalendarCache(login string, old []int) *yearCalendarCache {
	return &yearCalendarCache{login: login, old: old, years: map[int]yearCalendar{}, tried: map[int]bool{}}
}

// get returns year y's calendar, reading it together with the old years
// after it the first time it is asked for. It reports false when the year
// must go through the quarter windows instead: the request failed even
// alone, the user came back empty, or the days are not exactly one per date
// of the year. It returns an error only for a rate limit, which the quarter
// windows would run into as well.
func (cache *yearCalendarCache) get(ctx context.Context, c *Client, y int) (yearCalendar, bool, error) {
	login, old := cache.login, cache.old
	if !cache.tried[y] {
		// Read y and the not-yet-tried years after it, up to the chunk size,
		// halving on failure.
		var chunk []int
		for _, oy := range old {
			if oy >= y && !cache.tried[oy] && len(chunk) < maxYearsPerCalendarRequest {
				chunk = append(chunk, oy)
			}
		}
		for len(chunk) > 0 {
			got, err := c.readYearCalendars(ctx, login, chunk)
			if err == nil {
				for _, cy := range chunk {
					cache.tried[cy] = true
					if yc, valid := got[cy]; valid {
						cache.years[cy] = yc
					}
				}
				break
			}
			if isRateLimitError(err) {
				return yearCalendar{}, false, err
			}
			if len(chunk) == 1 || ctx.Err() != nil {
				cache.tried[chunk[0]] = true
				break
			}
			chunk = chunk[:len(chunk)/2]
		}
	}
	yc, ok := cache.years[y]
	return yc, ok, nil
}

// yearCalendarCache holds the calendar-only years read during one
// all-time fetch.
type yearCalendarCache struct {
	login string
	old   []int
	years map[int]yearCalendar
	tried map[int]bool
}

// readYearCalendars sends one calendar request for the quarter windows of
// years and returns each year whose days pass the whole-year check. It
// returns an error when the request failed as a whole.
func (c *Client) readYearCalendars(ctx context.Context, login string, years []int) (map[int]yearCalendar, error) {
	type slot struct {
		year     int
		from, to time.Time
	}
	var slots []slot
	for _, y := range years {
		// Old years end before now, so no window is clamped.
		for _, w := range contributionWindows(y, yearEnd(y)) {
			slots = append(slots, slot{y, w[0], w[1]})
		}
	}
	vars := map[string]any{"login": login}
	for i, sl := range slots {
		vars[fmt.Sprintf("f%d", i)] = sl.from.Format(time.RFC3339)
		vars[fmt.Sprintf("t%d", i)] = sl.to.Format(time.RFC3339)
	}
	data, errs, err := c.queryPartial(ctx, oldYearCalendarQuery(len(slots)), vars)
	if err != nil {
		return nil, err
	}
	if len(errs) > 0 {
		return nil, &GraphQLError{Errors: errs}
	}
	var resp struct {
		User map[string]*struct {
			TotalCommitContributions            int `json:"totalCommitContributions"`
			TotalPullRequestReviewContributions int `json:"totalPullRequestReviewContributions"`
			ContributionCalendar                struct {
				Weeks []struct {
					ContributionDays []struct {
						ContributionCount int    `json:"contributionCount"`
						Date              string `json:"date"`
					} `json:"contributionDays"`
				} `json:"weeks"`
			} `json:"contributionCalendar"`
		} `json:"user"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode data: %w", err)
	}
	if resp.User == nil {
		return nil, errNoUserData
	}
	got := map[int]*yearCalendar{}
	broken := map[int]bool{}
	for i, sl := range slots {
		cc := resp.User[fmt.Sprintf("w%d", i)]
		if cc == nil {
			broken[sl.year] = true
			continue
		}
		yc := got[sl.year]
		if yc == nil {
			yc = &yearCalendar{}
			got[sl.year] = yc
		}
		yc.total += cc.TotalCommitContributions
		yc.reviews += cc.TotalPullRequestReviewContributions
		for _, w := range cc.ContributionCalendar.Weeks {
			for _, d := range w.ContributionDays {
				t, err := time.Parse("2006-01-02", d.Date)
				if err != nil {
					continue
				}
				yc.days = append(yc.days, DailyContribution{Date: t, Count: d.ContributionCount})
			}
		}
	}
	out := map[int]yearCalendar{}
	for y, yc := range got {
		if !broken[y] && wholeYear(yc.days, y) {
			out[y] = *yc
		}
	}
	return out, nil
}

// wholeYear reports whether days holds exactly one entry for every date of
// year y, in order: what the four quarter windows of an old year return.
func wholeYear(days []DailyContribution, y int) bool {
	want := time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)
	for _, d := range days {
		if !d.Date.Equal(want) {
			return false
		}
		want = want.AddDate(0, 0, 1)
	}
	return want.Year() == y+1
}
