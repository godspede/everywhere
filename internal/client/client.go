// internal/client/client.go
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client talks to one Everything HTTP server. Construct with New.
type Client struct {
	Host     string
	Port     int
	Username string
	Password string

	HTTP    *http.Client
	Timeout time.Duration
}

// Config is the subset of internal/config.Config that Client needs. Avoids
// an internal/config import cycle and keeps the package self-contained.
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	Timeout  time.Duration
}

// New constructs a Client from a config snapshot. Timeout is applied to
// the underlying http.Client.
func New(cfg Config) *Client {
	return &Client{
		Host:     cfg.Host,
		Port:     cfg.Port,
		Username: cfg.Username,
		Password: cfg.Password,
		Timeout:  cfg.Timeout,
		HTTP:     &http.Client{Timeout: cfg.Timeout},
	}
}

func (c *Client) base() string {
	return fmt.Sprintf("http://%s:%d/", c.Host, c.Port)
}

// Search returns up to Query.Limit matches.
func (c *Client) Search(ctx context.Context, q Query) ([]Result, error) {
	nq, err := q.validate()
	if err != nil {
		return nil, &ClientError{Code: CodeUsage, Msg: err.Error()}
	}
	raw, err := c.fetch(ctx, nq.buildSearch())
	if err != nil {
		return nil, err
	}
	return rawToResults(raw)
}

// Count returns the total number of matches, ignoring Limit.
func (c *Client) Count(ctx context.Context, q Query) (int, error) {
	nq, err := q.validate()
	if err != nil {
		return 0, &ClientError{Code: CodeUsage, Msg: err.Error()}
	}
	raw, err := c.fetch(ctx, nq.buildCount())
	if err != nil {
		return 0, err
	}
	return raw.TotalResults, nil
}

// Probe issues a minimal request to verify the server is reachable and is
// in fact Everything. Returns ServerInfo on success.
func (c *Client) Probe(ctx context.Context) (ServerInfo, error) {
	v := url.Values{}
	v.Set("s", "")
	v.Set("j", "1")
	v.Set("count", "0")

	req, err := c.newRequest(ctx, v)
	if err != nil {
		return ServerInfo{}, &ClientError{Code: CodeGeneric, Msg: "build probe request", Err: err}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return ServerInfo{}, classifyTransport(c.Host, c.Port, err)
	}
	defer resp.Body.Close()

	info := ServerInfo{Host: c.Host, Port: c.Port}
	if s := resp.Header.Get("Server"); s != "" {
		info.Version = parseServerHeader(s)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return info, authFail(c.Host, c.Port)
	}
	if resp.StatusCode != http.StatusOK {
		return info, unexpected(c.Host, c.Port, fmt.Sprintf("HTTP %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return info, &ClientError{Code: CodeGeneric, Msg: "read probe body", Err: err}
	}
	var raw rawResponse
	if jerr := json.Unmarshal(body, &raw); jerr != nil {
		return info, unexpected(c.Host, c.Port, "response was not Everything JSON")
	}
	return info, nil
}

func (c *Client) fetch(ctx context.Context, v url.Values) (rawResponse, error) {
	req, err := c.newRequest(ctx, v)
	if err != nil {
		return rawResponse{}, &ClientError{Code: CodeGeneric, Msg: "build request", Err: err}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return rawResponse{}, classifyTransport(c.Host, c.Port, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return rawResponse{}, authFail(c.Host, c.Port)
	}
	if resp.StatusCode != http.StatusOK {
		return rawResponse{}, unexpected(c.Host, c.Port, fmt.Sprintf("HTTP %d", resp.StatusCode))
	}
	// Cap response to a sane size to avoid pathological memory use; Everything
	// honours `count` so this is a defence in depth.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20)) // 64 MiB
	if err != nil {
		return rawResponse{}, &ClientError{Code: CodeGeneric, Msg: "read response", Err: err}
	}
	var raw rawResponse
	if jerr := json.Unmarshal(body, &raw); jerr != nil {
		return rawResponse{}, unexpected(c.Host, c.Port, "response was not valid JSON")
	}
	return raw, nil
}

func (c *Client) newRequest(ctx context.Context, v url.Values) (*http.Request, error) {
	u := c.base() + "?" + v.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	return req, nil
}

// classifyTransport maps net/http transport errors to ClientError values.
// Connect-refused, DNS, and timeouts all become CodeUnreach. The error
// itself is wrapped so callers can errors.As to net.Error if they want
// to distinguish timeout from connect-refused for retry decisions.
func classifyTransport(host string, port int, err error) error {
	return unreach(host, port, err)
}

// parseServerHeader extracts a version-ish suffix from a Server header
// like "ES-Everything/1.4.1.1024". Returns the substring after the first
// "/", or "" if no slash is present (real Everything 1.4.x sends
// `Server: Everything HTTP Server` with no version, and echoing the
// whole header would print "Everything Everything HTTP Server" in the
// status line).
func parseServerHeader(s string) string {
	if i := strings.IndexByte(s, '/'); i >= 0 && i+1 < len(s) {
		return s[i+1:]
	}
	return ""
}

// rawToResults converts an Everything JSON response into []Result.
// Path is composed as path + os-separator + name. Size and date fields
// are parsed when present; missing/empty fields leave Result zero-valued.
func rawToResults(raw rawResponse) ([]Result, error) {
	out := make([]Result, 0, len(raw.Results))
	for _, e := range raw.Results {
		full := e.Name
		if e.Path != "" {
			full = e.Path + string(pathSeparator) + e.Name
		}
		r := Result{
			Path:  full,
			IsDir: strings.EqualFold(e.Type, "folder"),
		}
		if e.Size != "" {
			if n, err := strconv.ParseInt(e.Size, 10, 64); err == nil {
				r.Size = n
			}
		}
		if e.DateModified != "" {
			r.Modified = filetimeStringToTime(e.DateModified)
		}
		if e.DateCreated != "" {
			r.Created = filetimeStringToTime(e.DateCreated)
		}
		out = append(out, r)
	}
	return out, nil
}

// pathSeparator is hard-coded to '\\' because Everything is a Windows
// product and returns Windows-style paths regardless of the client OS.
// A Linux-hosted client just propagates them as-is.
const pathSeparator = '\\'

// filetimeStringToTime parses a Windows FILETIME string (100-nanosecond
// intervals since 1601-01-01 UTC). Returns the zero time on parse error.
func filetimeStringToTime(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	// Windows FILETIME epoch is 1601-01-01 UTC; Unix epoch is 1970-01-01
	// UTC. Difference is 11644473600 seconds = 116444736000000000 hundreds-of-ns.
	const epochDiff = 116444736000000000
	return time.Unix(0, (n-epochDiff)*100).UTC()
}
