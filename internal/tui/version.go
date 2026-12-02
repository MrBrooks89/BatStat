package tui

import (
	"regexp"
	"runtime/debug"
)

// Go can stamp untagged VCS builds with a timestamp and revision instead
// of "(devel)". Match its pseudo-version forms, including prerelease bases.
var pseudoVersion = regexp.MustCompile(`^v[0-9]+\.(0\.0-|[0-9]+\.[0-9]+-([^+]*\.)?0\.)[0-9]{14}-[A-Za-z0-9]+(\+.*)?$`)

func runningTitle() string {
	const developmentTitle = "BatStat (development build)"
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return developmentTitle
	}
	version := info.Main.Version
	if version == "" || version == "(devel)" || pseudoVersion.MatchString(version) {
		return developmentTitle
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.modified" && setting.Value == "true" {
			return developmentTitle
		}
	}
	return "BatStat " + version
}
