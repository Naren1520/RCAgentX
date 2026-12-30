// Package page is cursor pagination for list endpoints.
//
// A list is ordered by a timestamp and then an id, and a page ends with an
// opaque cursor naming the last row sent. The next request sends it back and
// gets the rows after that one. Unlike page numbers, this stays correct while
// rows are being added, and each page costs the same however deep it is.
package page

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"rcagentx/packages/common/apperr"
)

// Cursor names the last row of the page before.
type Cursor struct {
	At time.Time `json:"t"`
	ID string    `json:"i"`
}

// IsZero reports whether this is the start of the list.
func (c Cursor) IsZero() bool { return c.ID == "" }

// Encode makes the opaque string sent to clients.
func (c Cursor) Encode() string {
	raw, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// Decode reads a cursor a client sent back. An empty string is the first page.
func Decode(s string) (Cursor, error) {
	if s == "" {
		return Cursor{}, nil
	}
	bad := apperr.Invalid("That page cursor is not valid. Start again from the first page.")
	if len(s) > 200 {
		return Cursor{}, bad
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, bad
	}
	var c Cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.At.IsZero() || uuid.Validate(c.ID) != nil {
		return Cursor{}, bad
	}
	return c, nil
}

// Request is one page asked for by a client.
type Request struct {
	Limit int
	After Cursor
}

// Parse reads ?limit= and ?cursor=. A missing limit is def; more than max is an error.
func Parse(r *http.Request, def, max int) (Request, error) {
	q := r.URL.Query()
	req := Request{Limit: def}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > max {
			return Request{}, apperr.Invalid("limit must be a whole number from 1 to " + strconv.Itoa(max) + ".")
		}
		req.Limit = n
	}
	after, err := Decode(q.Get("cursor"))
	if err != nil {
		return Request{}, err
	}
	req.After = after
	return req, nil
}

// Cut trims rows fetched with LIMIT limit+1 to one page and returns the cursor
// for the next, or nil when these are the last rows. key names a row's place.
func Cut[T any](rows []T, limit int, key func(T) Cursor) ([]T, *string) {
	if len(rows) <= limit {
		return rows, nil
	}
	rows = rows[:limit]
	next := key(rows[limit-1]).Encode()
	return rows, &next
}
