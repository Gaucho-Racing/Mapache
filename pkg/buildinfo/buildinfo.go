package buildinfo

const unknown = "unknown"

const shortLength = 7

// Set at link time: -ldflags "-X github.com/gaucho-racing/mapache/pkg/buildinfo.Commit=<sha>".
var (
	Commit  = unknown
	BuiltAt = unknown
)

type Info struct {
	Commit      string `json:"commit"`
	CommitShort string `json:"commit_short"`
	BuiltAt     string `json:"built_at"`
}

func Get() Info {
	return Info{Commit: Commit, CommitShort: short(Commit), BuiltAt: BuiltAt}
}

func short(commit string) string {
	if len(commit) <= shortLength {
		return commit
	}
	return commit[:shortLength]
}
