package buildinfo

import "strings"

const unknown = "unknown"

const shortLength = 7

// Set at link time: -ldflags "-X github.com/gaucho-racing/mapache/pkg/buildinfo.Commit=<sha>".
// Version is only set on release builds, from the v* tag.
var (
	Commit  = unknown
	BuiltAt = unknown
	Version = ""
)

type Info struct {
	Commit      string `json:"commit"`
	CommitShort string `json:"commit_short"`
	BuiltAt     string `json:"built_at"`
	Version     string `json:"version,omitempty"`
}

func Get() Info {
	return Info{Commit: Commit, CommitShort: short(Commit), BuiltAt: BuiltAt, Version: strings.TrimPrefix(Version, "v")}
}

func short(commit string) string {
	if len(commit) <= shortLength {
		return commit
	}
	return commit[:shortLength]
}
