package version

var (
	version string
	commit  string
	date    string
)

type Info struct {
	Version string
	Date    string
	Commit  string
}

func GetVersionInfo() Info {
	return Info{
		Version: version,
		Date:    date,
		Commit:  commit,
	}
}

// GetVersion returns the version set at build time. A build without version flags, such as a plain
// "go build", reports "dev": the version is used as an AWS tag value, and tag values cannot be empty.
func GetVersion() string {
	if version == "" {
		return "dev"
	}

	return version
}
