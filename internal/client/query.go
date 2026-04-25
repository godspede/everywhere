// internal/client/query.go
package client

import (
	"fmt"
	"net/url"
	"strconv"
)

// Sort identifiers accepted by --sort, mapped to the strings Everything's
// HTTP API expects.
var sortMap = map[string]string{
	"name":     "name",
	"path":     "path",
	"size":     "size",
	"modified": "date_modified",
	"created":  "date_created",
}

// Column identifiers accepted by --columns, mapped to the
// `<x>_column=1` flags Everything's HTTP API expects. "path" is always
// requested implicitly and need not appear here, but is included so the
// validator accepts it as a user-facing label.
var columnMap = map[string]string{
	"path":     "path_column",
	"size":     "size_column",
	"modified": "date_modified_column",
	"created":  "date_created_column",
}

// Query is a typed search request. Construct directly from CLI flags.
type Query struct {
	Text    string   // user's search expression; passed verbatim as `s=`
	From    string   // optional path prefix; prepended as `path:"<from>" ` to Text
	Limit   int      // 0 means "no limit specified" — caller must supply default
	Regex   bool
	Case    bool
	Sort    string   // user-facing label: name|path|size|modified|created
	Columns []string // user-facing labels; "path" is always implicit
}

// validate returns the Query (with normalized fields) or an error suitable
// for surfacing as exit code 2 (usage).
func (q Query) validate() (Query, error) {
	if q.Sort != "" {
		if _, ok := sortMap[q.Sort]; !ok {
			return q, fmt.Errorf("invalid --sort %q (want: name, path, size, modified, created)", q.Sort)
		}
	}
	for _, c := range q.Columns {
		if _, ok := columnMap[c]; !ok {
			return q, fmt.Errorf("invalid --columns entry %q (want: path, size, modified, created)", c)
		}
	}
	return q, nil
}

// composedText returns the final `s=` value, applying --from if set.
// Everything's path operator is `path:"<dir>"` followed by other terms.
func (q Query) composedText() string {
	if q.From == "" {
		return q.Text
	}
	return fmt.Sprintf(`path:"%s" %s`, q.From, q.Text)
}

// buildSearch returns url.Values for a full-results search request.
func (q Query) buildSearch() url.Values {
	v := url.Values{}
	v.Set("s", q.composedText())
	v.Set("j", "1")
	v.Set("path_column", "1") // always; Result.Path requires it

	if q.Limit > 0 {
		v.Set("count", strconv.Itoa(q.Limit))
	}
	if q.Regex {
		v.Set("regex", "1")
	}
	if q.Case {
		v.Set("case", "1")
	}
	if q.Sort != "" {
		v.Set("sort", sortMap[q.Sort])
		v.Set("ascending", "1")
	}
	for _, c := range q.Columns {
		if k := columnMap[c]; k != "" && k != "path_column" {
			v.Set(k, "1")
		}
	}
	return v
}

// buildCount returns url.Values for a count-only request (count=0 makes
// Everything return totalResults without serializing rows).
func (q Query) buildCount() url.Values {
	v := url.Values{}
	v.Set("s", q.composedText())
	v.Set("j", "1")
	v.Set("count", "0")
	if q.Regex {
		v.Set("regex", "1")
	}
	if q.Case {
		v.Set("case", "1")
	}
	return v
}
