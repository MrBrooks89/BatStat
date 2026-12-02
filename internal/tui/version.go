package tui

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// Go can stamp untagged VCS builds with a timestamp and revision instead
// of "(devel)". Match its pseudo-version forms, including prerelease bases.
var pseudoVersion = regexp.MustCompile(`^v[0-9]+\.(0\.0-|[0-9]+\.[0-9]+-([^+]*\.)?0\.)[0-9]{14}-[A-Za-z0-9]+(\+.*)?$`)

func runningTitle() string {
	info, _ := debug.ReadBuildInfo()
	return titleFromBuildInfo(info)
}

func titleFromBuildInfo(info *debug.BuildInfo) string {
	const developmentTitle = "BatStat (development build)"
	if info == nil {
		return developmentTitle
	}
	version := info.Main.Version
	if version == "" || version == "(devel)" || pseudoVersion.MatchString(version) {
		return developmentTitle
	}
	// Go appends +dirty to a tagged version, or .dirty after +incompatible.
	if clean, dirty := strings.CutSuffix(version, "+dirty"); dirty {
		return "BatStat " + clean + " (modified build)"
	}
	if strings.HasSuffix(version, "+incompatible.dirty") {
		return "BatStat " + strings.TrimSuffix(version, ".dirty") + " (modified build)"
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.modified" && setting.Value == "true" {
			return "BatStat " + version + " (modified build)"
		}
	}
	return "BatStat " + version
}
