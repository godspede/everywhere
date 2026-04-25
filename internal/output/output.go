// Package output formats client.Result slices for human and machine consumers.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/godspede/everywhere/internal/client"
)

// Paths writes one absolute path per line to w. If truncatedBy > 0, a
// footer is appended to the same writer. For the CLI default behaviour
// where the footer must go to stderr, use PathsTo instead.
func Paths(w io.Writer, results []client.Result, truncatedBy int) error {
	return PathsTo(w, w, results, truncatedBy)
}

// PathsTo writes paths to stdout and (if truncatedBy > 0) the truncation
// footer to stderr.
func PathsTo(stdout, stderr io.Writer, results []client.Result, truncatedBy int) error {
	for _, r := range results {
		if _, err := fmt.Fprintln(stdout, r.Path); err != nil {
			return err
		}
	}
	if truncatedBy > 0 {
		_, err := fmt.Fprintf(stderr, "… %d more matches (use --limit, --count, or --json)\n", truncatedBy)
		return err
	}
	return nil
}

// Columns writes tab-separated rows. cols is the user-facing label set
// from --columns; "path" is always present.
func Columns(w io.Writer, results []client.Result, cols []string) error {
	if len(cols) == 0 {
		cols = []string{"path"}
	}
	for _, r := range results {
		parts := make([]string, 0, len(cols))
		for _, c := range cols {
			parts = append(parts, columnValue(r, c))
		}
		if _, err := fmt.Fprintln(w, strings.Join(parts, "\t")); err != nil {
			return err
		}
	}
	return nil
}

func columnValue(r client.Result, col string) string {
	switch col {
	case "path":
		return r.Path
	case "size":
		return strconv.FormatInt(r.Size, 10)
	case "modified":
		if r.Modified.IsZero() {
			return ""
		}
		return r.Modified.Format(time.RFC3339)
	case "created":
		if r.Created.IsZero() {
			return ""
		}
		return r.Created.Format(time.RFC3339)
	default:
		return ""
	}
}

// JSON writes a JSON array of result objects to w. Always emits an array,
// even for nil/empty input.
func JSON(w io.Writer, results []client.Result) error {
	if results == nil {
		results = []client.Result{}
	}
	enc := json.NewEncoder(w)
	return enc.Encode(results)
}
