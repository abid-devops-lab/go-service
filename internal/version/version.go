package version

import "runtime/debug"

// Set at link time via -ldflags "-X github.com/devops-academy/go-service/internal/version.Version=..."
var (
	Version   = "0.1.0-dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// Info holds immutable build metadata for the running binary.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	GoVersion string `json:"go_version"`
}

// Get returns build metadata, falling back to Go build info when Commit is unset.
func Get() Info {
	commit := Commit
	goVer := "unknown"

	if bi, ok := debug.ReadBuildInfo(); ok {
		goVer = bi.GoVersion
		if commit == "unknown" {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" && s.Value != "" {
					commit = s.Value
					if len(commit) > 7 {
						commit = commit[:7]
					}
					break
				}
			}
		}
	}

	return Info{
		Version:   Version,
		Commit:    commit,
		BuildDate: BuildDate,
		GoVersion: goVer,
	}
}
