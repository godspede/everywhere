// internal/client/types.go
package client

import "time"

// Result is one match returned from Everything.
type Result struct {
	// Path is the absolute filesystem path. Always populated.
	Path string `json:"path"`

	// Size in bytes. Zero if not requested.
	Size int64 `json:"size,omitempty"`

	// Modified is the file's modification time. Zero if not requested.
	Modified time.Time `json:"modified,omitempty"`

	// Created is the file's creation time. Zero if not requested.
	Created time.Time `json:"created,omitempty"`

	// IsDir is true for directory matches.
	IsDir bool `json:"is_dir,omitempty"`
}

// ServerInfo is the result of probing the HTTP server.
type ServerInfo struct {
	Host    string `json:"host"`
	Port    int    `json:"port"`
	Version string `json:"version,omitempty"` // best-effort, parsed from Server header
}

// rawResponse is Everything's JSON response shape. Values arrive as strings;
// numeric fields are parsed in client.go before being mapped to Result.
type rawResponse struct {
	TotalResults int        `json:"totalResults"`
	Results      []rawEntry `json:"results"`
}

type rawEntry struct {
	Type         string `json:"type"`           // "file" or "folder"
	Name         string `json:"name"`
	Path         string `json:"path"`           // requires path_column=1
	Size         string `json:"size,omitempty"` // requires size_column=1
	DateModified string `json:"date_modified,omitempty"`
	DateCreated  string `json:"date_created,omitempty"`
}
