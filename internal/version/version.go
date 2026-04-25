// Package version exposes build identification injected via -ldflags at
// link time. Defaults to "dev" / "" when running from `go run` or an
// unstamped local build.
package version

var (
	// Version is the semver tag of this build, e.g. "v1.2.3". "dev" for
	// unstamped builds.
	Version = "dev"

	// Commit is the short git SHA of this build. Empty for unstamped builds.
	Commit = ""
)

// String returns a human-readable identifier like "v1.2.3 (abc1234)" or
// "dev" if no commit is stamped.
func String() string {
	if Commit == "" {
		return Version
	}
	return Version + " (" + Commit + ")"
}
