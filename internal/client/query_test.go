// internal/client/query_test.go
package client

import (
	"net/url"
	"strings"
	"testing"
)

func TestQuery_BuildSearch_Defaults(t *testing.T) {
	q := Query{Text: "*.pdf", Limit: 100}
	v := q.buildSearch()
	if v.Get("s") != "*.pdf" {
		t.Errorf("s: got %q", v.Get("s"))
	}
	if v.Get("j") != "1" {
		t.Errorf("j: got %q", v.Get("j"))
	}
	if v.Get("path_column") != "1" {
		t.Errorf("path_column should always be set")
	}
	if v.Get("count") != "100" {
		t.Errorf("count: got %q", v.Get("count"))
	}
	if v.Get("regex") != "" {
		t.Errorf("regex should not be set: got %q", v.Get("regex"))
	}
}

func TestQuery_BuildSearch_AllFlags(t *testing.T) {
	q := Query{
		Text:    `\d+\.log`,
		Limit:   50,
		Regex:   true,
		Case:    true,
		Sort:    "size",
		Columns: []string{"path", "size", "modified", "created"},
	}
	v := q.buildSearch()
	checks := map[string]string{
		"s":                    `\d+\.log`,
		"j":                    "1",
		"regex":                "1",
		"case":                 "1",
		"count":                "50",
		"sort":                 "size",
		"ascending":            "1",
		"path_column":          "1",
		"size_column":          "1",
		"date_modified_column": "1",
		"date_created_column":  "1",
	}
	for k, want := range checks {
		if got := v.Get(k); got != want {
			t.Errorf("%s: got %q, want %q", k, got, want)
		}
	}
}

func TestQuery_BuildCount(t *testing.T) {
	q := Query{Text: "*.pdf"}
	v := q.buildCount()
	if v.Get("s") != "*.pdf" || v.Get("j") != "1" {
		t.Errorf("got %v", v)
	}
	if v.Get("count") != "0" {
		t.Errorf("count: got %q, want 0", v.Get("count"))
	}
}

func TestQuery_FromPrefix(t *testing.T) {
	// --from D:\repo prepends path:"D:\repo " to the user's text.
	q := Query{Text: "*.pdf", From: `D:\repo`}
	v := q.buildSearch()
	s := v.Get("s")
	if !strings.HasPrefix(s, `path:"D:\repo" `) {
		t.Errorf("s: got %q, want path: prefix", s)
	}
	if !strings.HasSuffix(s, "*.pdf") {
		t.Errorf("s: got %q, want *.pdf suffix", s)
	}
}

func TestQuery_RejectInvalidSort(t *testing.T) {
	q := Query{Sort: "bogus"}
	if _, err := q.validate(); err == nil {
		t.Fatal("expected error for invalid sort")
	}
}

func TestQuery_RejectInvalidColumn(t *testing.T) {
	q := Query{Columns: []string{"path", "wat"}}
	if _, err := q.validate(); err == nil {
		t.Fatal("expected error for invalid column")
	}
}

// Make sure the URL encodes special chars cleanly.
func TestQuery_URLEncoding(t *testing.T) {
	q := Query{Text: `name with space & ampersand`}
	v := q.buildSearch()
	enc := v.Encode()
	parsed, err := url.ParseQuery(enc)
	if err != nil {
		t.Fatalf("ParseQuery: %v", err)
	}
	if parsed.Get("s") != `name with space & ampersand` {
		t.Errorf("round-trip: got %q", parsed.Get("s"))
	}
}
