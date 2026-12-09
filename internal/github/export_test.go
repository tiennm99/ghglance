package github

import "time"

// SetSerialFetch exposes Client.serialFetch to the external live test.
func SetSerialFetch(c *Client, on bool) { c.serialFetch = on }

// SetNow exposes Client.now to the external live test.
func SetNow(c *Client, now time.Time) { c.now = func() time.Time { return now } }
