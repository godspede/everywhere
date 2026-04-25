package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/godspede/everywhere/internal/client"
)

func sampleResults() []client.Result {
	t1 := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	return []client.Result{
		{Path: `D:\a\foo.pdf`, Size: 100, Modified: t1},
		{Path: `D:\b\bar.pdf`, Size: 200, Modified: t1.Add(24 * time.Hour)},
	}
}

func TestPaths_BarePathsOnePerLine(t *testing.T) {
	var buf bytes.Buffer
	if err := Paths(&buf, sampleResults(), 0); err != nil {
		t.Fatal(err)
	}
	want := "D:\\a\\foo.pdf\nD:\\b\\bar.pdf\n"
	if buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestPaths_TruncationFooterToStderr(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := PathsTo(&stdout, &stderr, sampleResults(), 423); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "D:\\a\\foo.pdf") {
		t.Errorf("stdout missing data: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "423 more matches") {
		t.Errorf("stderr missing footer: %q", stderr.String())
	}
}

func TestColumns_TabSeparated(t *testing.T) {
	var buf bytes.Buffer
	if err := Columns(&buf, sampleResults(), []string{"path", "size", "modified"}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	parts := strings.Split(lines[0], "\t")
	if len(parts) != 3 {
		t.Fatalf("cols: got %d, want 3", len(parts))
	}
	if parts[0] != `D:\a\foo.pdf` {
		t.Errorf("path col: got %q", parts[0])
	}
	if parts[1] != "100" {
		t.Errorf("size col: got %q", parts[1])
	}
	if _, err := time.Parse(time.RFC3339, parts[2]); err != nil {
		t.Errorf("modified col not RFC3339: %q", parts[2])
	}
}

func TestJSON_AlwaysArray(t *testing.T) {
	cases := [][]client.Result{
		nil,
		{},
		sampleResults()[:1],
		sampleResults(),
	}
	for i, in := range cases {
		var buf bytes.Buffer
		if err := JSON(&buf, in); err != nil {
			t.Fatal(err)
		}
		var arr []map[string]any
		if err := json.Unmarshal(buf.Bytes(), &arr); err != nil {
			t.Fatalf("case %d: not an array: %v\n%s", i, err, buf.String())
		}
	}
}

func TestJSON_OmitsZeroFields(t *testing.T) {
	in := []client.Result{{Path: `D:\a`}}
	var buf bytes.Buffer
	if err := JSON(&buf, in); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	if strings.Contains(s, "size") || strings.Contains(s, "modified") || strings.Contains(s, "created") {
		t.Errorf("zero fields leaked into JSON: %s", s)
	}
}
