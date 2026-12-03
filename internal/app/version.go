package app

import (
	"runtime/debug"
	"strings"
	"time"
)

// The version of the program (issue #188) is read from what the toolchain
// writes into the binary, never from a constant in the source: a constant
// would be a second home for what the tag says, and wrong the first time a
// release forgot it. `-version` prints the line, and the help shows it last.

// VersionLine returns the line that says which version of termreader this
// is, from the build information of the running binary (VersionOf).
func VersionLine() string {
	info, _ := debug.ReadBuildInfo()
	return VersionOf(info)
}

// VersionOf returns the version line for a build information, nil for none:
//
//   - installed with `go install …@v0.9.0`: "termreader v0.9.0";
//   - built from a clone: the version the toolchain worked out from the
//     tags, then the commit (short) and its date, and "modified" when the
//     tree had changes, such as
//     "termreader v0.9.1-0.20261203155633-9a9256455481 (9a92564, 2026-12-03,
//     modified)";
//   - nothing to go by (no build information, or "(devel)" without a
//     commit): "termreader (unknown version)".
//
// The toolchain's "+dirty" is left out of the version: "modified" says it.
func VersionOf(info *debug.BuildInfo) string {
	if info == nil {
		return "termreader (unknown version)"
	}

	version := strings.TrimSuffix(info.Main.Version, "+dirty")
	if version == "" || version == "(devel)" {
		version = "(unknown version)"
	}

	var revision, date string
	modified := false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.time":
			if t, err := time.Parse(time.RFC3339, s.Value); err == nil {
				date = t.UTC().Format(time.DateOnly)
			}
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}

	var details []string
	if revision != "" {
		details = append(details, revision[:min(len(revision), 7)])
	}
	if date != "" {
		details = append(details, date)
	}
	if modified {
		details = append(details, "modified")
	}

	line := "termreader " + version
	if len(details) > 0 {
		line += " (" + strings.Join(details, ", ") + ")"
	}
	return line
}
