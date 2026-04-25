// cmd/everywhere/main.go — CLI entry point. Wiring only: parses flags,
// loads config, dispatches to the right subcommand, maps errors to exit
// codes. All business logic lives in internal/.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/godspede/everywhere/internal/client"
	"github.com/godspede/everywhere/internal/config"
	"github.com/godspede/everywhere/internal/output"
	"github.com/godspede/everywhere/internal/version"
)

func main() {
	code := run(os.Args[1:], os.Stdout, os.Stderr)
	os.Exit(code)
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("everywhere", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		cfgPath = fs.String("config", config.DefaultConfigPath(), "path to config.toml")
		asJSON  = fs.Bool("json", false, "emit JSON instead of human-readable output")
		verbose = fs.Bool("verbose", false, "extra diagnostics on stderr")
		showVer = fs.Bool("version", false, "print version and exit")
	)
	fs.Usage = func() {
		fmt.Fprintln(stderr, usageText)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *showVer {
		fmt.Fprintln(stdout, version.String())
		return 0
	}

	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return 2
	}

	sub, subArgs := rest[0], rest[1:]
	switch sub {
	case "search":
		return runSearch(*cfgPath, *asJSON, *verbose, subArgs, stdout, stderr)
	case "count":
		return runCount(*cfgPath, *asJSON, subArgs, stdout, stderr)
	case "status":
		return runStatus(*cfgPath, *asJSON, stdout, stderr)
	case "config":
		return runConfig(*cfgPath, subArgs, stdout, stderr)
	case "help", "-h", "--help":
		fs.Usage()
		return 0
	default:
		fmt.Fprintf(stderr, "unknown subcommand: %s\n", sub)
		fs.Usage()
		return 2
	}
}

const usageText = `usage: everywhere [global flags] <subcommand> [args]

Subcommands:
  search <query>  -- find files; one path per line
  count <query>   -- print only the number of matches
  status          -- ping the HTTP server
  config path     -- print the active config file path

Global flags:
  --config <path>  override config file location
  --json           emit JSON
  --verbose        extra diagnostics
  --version        print version

Run 'everywhere search --help' for search-specific flags.`

func loadConfig(path string, stderr io.Writer) (config.Config, int) {
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return cfg, 3
	}
	return cfg, 0
}

func clientFromConfig(cfg config.Config) *client.Client {
	return client.New(client.Config{
		Host:     cfg.Host,
		Port:     cfg.Port,
		Username: cfg.Username,
		Password: cfg.Password,
		Timeout:  cfg.Timeout,
	})
}

func mapErr(err error, stderr io.Writer) int {
	if err == nil {
		return 0
	}
	var ce *client.ClientError
	if errors.As(err, &ce) {
		switch ce.Code {
		case client.CodeUnreach:
			fmt.Fprintln(stderr, ce.Error())
			fmt.Fprintln(stderr, unreachHint)
		case client.CodeAuth:
			fmt.Fprintln(stderr, ce.Error())
			fmt.Fprintln(stderr, "Check `username` and `password` in your config and Everything's HTTP Server settings.")
		default:
			fmt.Fprintln(stderr, ce.Error())
		}
		return int(ce.Code)
	}
	fmt.Fprintln(stderr, err)
	return 1
}

const unreachHint = `If Everything is not running: install or start it from https://www.voidtools.com/
If it is running but the HTTP server is off: open Everything → Tools → Options → HTTP Server, check 'Enable HTTP server', set the port to match your config, click OK, restart Everything.
If the port is wrong: edit your config to match Everything's HTTP Server port.`

// ----- search -----

func runSearch(cfgPath string, asJSON, verbose bool, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		limit  = fs.Int("limit", 0, "max results (overrides config default_limit)")
		regex  = fs.Bool("regex", false, "treat query as regex")
		caseSn = fs.Bool("case", false, "case-sensitive match")
		sortBy = fs.String("sort", "name", "sort by: name|path|size|modified|created")
		cols   = fs.String("columns", "", "comma-separated columns: path,size,modified,created")
		from   = fs.String("from", "", "restrict to a path prefix (Everything's path: operator)")
	)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "usage: everywhere search <query> [flags]")
		return 2
	}
	// Detect flags that were not parsed because a positional argument appeared
	// before them (Go's flag package stops at the first non-flag argument).
	// Treat any remaining "-foo" token as an unrecognised flag.
	for _, a := range rest[1:] {
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(stderr, "flag provided but not parsed: %s (put flags before the query)\n", a)
			return 2
		}
	}
	queryText := strings.Join(rest, " ")

	cfg, code := loadConfig(cfgPath, stderr)
	if code != 0 {
		return code
	}

	if *limit == 0 {
		*limit = cfg.DefaultLimit
	}
	var columns []string
	if *cols != "" {
		for _, c := range strings.Split(*cols, ",") {
			columns = append(columns, strings.TrimSpace(c))
		}
	}

	q := client.Query{
		Text:    queryText,
		From:    *from,
		Limit:   *limit + 1, // ask for one extra so we can detect truncation
		Regex:   *regex,
		Case:    *caseSn,
		Sort:    *sortBy,
		Columns: columns,
	}

	c := clientFromConfig(cfg)
	res, err := c.Search(context.Background(), q)
	if err != nil {
		return mapErr(err, stderr)
	}

	truncatedBy := 0
	if len(res) > *limit {
		truncatedBy = -1
		res = res[:*limit]
	}
	if truncatedBy != 0 || verbose {
		if n, cerr := c.Count(context.Background(), client.Query{Text: queryText, From: *from, Regex: *regex, Case: *caseSn}); cerr == nil {
			truncatedBy = n - *limit
			if truncatedBy < 0 {
				truncatedBy = 0
			}
		} else {
			truncatedBy = 0
		}
	}

	switch {
	case asJSON:
		return mapErr(output.JSON(stdout, res), stderr)
	case len(columns) > 1 || (len(columns) == 1 && columns[0] != "path"):
		if err := output.Columns(stdout, res, columns); err != nil {
			return mapErr(err, stderr)
		}
		if truncatedBy > 0 {
			fmt.Fprintf(stderr, "… %d more matches (use --limit, --count, or --json)\n", truncatedBy)
		}
		return 0
	default:
		return mapErr(output.PathsTo(stdout, stderr, res, truncatedBy), stderr)
	}
}

// ----- count -----

func runCount(cfgPath string, asJSON bool, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("count", flag.ContinueOnError)
	fs.SetOutput(stderr)
	regex := fs.Bool("regex", false, "treat query as regex")
	caseSn := fs.Bool("case", false, "case-sensitive match")
	from := fs.String("from", "", "restrict to a path prefix")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "usage: everywhere count <query> [flags]")
		return 2
	}
	queryText := strings.Join(rest, " ")

	cfg, code := loadConfig(cfgPath, stderr)
	if code != 0 {
		return code
	}
	c := clientFromConfig(cfg)
	n, err := c.Count(context.Background(), client.Query{Text: queryText, From: *from, Regex: *regex, Case: *caseSn})
	if err != nil {
		return mapErr(err, stderr)
	}
	if asJSON {
		fmt.Fprintf(stdout, "{\"count\": %d}\n", n)
	} else {
		fmt.Fprintln(stdout, n)
	}
	return 0
}

// ----- status -----

func runStatus(cfgPath string, asJSON bool, stdout, stderr io.Writer) int {
	cfg, code := loadConfig(cfgPath, stderr)
	if code != 0 {
		return code
	}
	c := clientFromConfig(cfg)
	info, err := c.Probe(context.Background())
	if err != nil {
		if asJSON {
			fmt.Fprintf(stdout, "{\"ok\": false}\n")
		}
		return mapErr(err, stderr)
	}
	if asJSON {
		fmt.Fprintf(stdout, "{\"ok\": true, \"host\": %q, \"port\": %d, \"version\": %q}\n", info.Host, info.Port, info.Version)
	} else {
		if info.Version != "" {
			fmt.Fprintf(stdout, "ok — Everything %s at %s:%d\n", info.Version, info.Host, info.Port)
		} else {
			fmt.Fprintf(stdout, "ok — server at %s:%d\n", info.Host, info.Port)
		}
	}
	return 0
}

// ----- config -----

func runConfig(cfgPath string, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "path" {
		fmt.Fprintln(stderr, "usage: everywhere config path")
		return 2
	}
	fmt.Fprintln(stdout, cfgPath)
	return 0
}
