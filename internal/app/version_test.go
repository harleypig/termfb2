package app

import (
	"regexp"
	"runtime/debug"
	"testing"
)

// The version line for each kind of build information the toolchain writes
// (issue #188). The values are made up in the shape `go version -m` showed
// for real builds: an install of a tag, a clone after a tag, a clone with a
// changed tree, a worktree build that holds nothing, and no information.
//
// Goes red if the commit or its date is left out, "+dirty" stays in the
// version, the word for a changed tree is missing, or a build with nothing
// to go by says anything but "(unknown version)".
func TestVersionOf(t *testing.T) {
	vcs := func(revision, when, modified string) []debug.BuildSetting {
		return []debug.BuildSetting{
			{Key: "vcs", Value: "git"},
			{Key: "vcs.revision", Value: revision},
			{Key: "vcs.time", Value: when},
			{Key: "vcs.modified", Value: modified},
		}
	}
	const commit = "9a9256455481dd939557ada26d1b7363fa881629"
	const pseudo = "v0.9.1-0.20261203155633-9a9256455481"

	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{
			name: "a release, installed",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v0.9.0"}},
			want: "termreader v0.9.0",
		},
		{
			// built from a clone exactly at the tag: the toolchain gives the
			// tag as the version and the commit as well, and the line keeps
			// the commit, as for any build from a clone. Goes red if the
			// details are dropped for a version that looks like a release.
			name: "a clone at a release tag",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: "v0.9.0"},
				Settings: vcs(commit, "2026-12-02T18:00:00Z", "false"),
			},
			want: "termreader v0.9.0 (9a92564, 2026-12-02)",
		},
		{
			name: "a commit after a release",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: pseudo},
				Settings: vcs(commit, "2026-12-03T15:56:33Z", "false"),
			},
			want: "termreader " + pseudo + " (9a92564, 2026-12-03)",
		},
		{
			name: "a changed tree",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: pseudo + "+dirty"},
				Settings: vcs(commit, "2026-12-03T15:56:33Z", "true"),
			},
			want: "termreader " + pseudo + " (9a92564, 2026-12-03, modified)",
		},
		{
			name: "the date is the commit's in UTC",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: pseudo},
				Settings: vcs(commit, "2026-12-03T23:30:00-05:00", "false"),
			},
			want: "termreader " + pseudo + " (9a92564, 2026-12-04)",
		},
		{
			name: "nothing in the build information",
			info: &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			want: "termreader (unknown version)",
		},
		{
			name: "no build information",
			info: nil,
			want: "termreader (unknown version)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := VersionOf(tt.info); got != tt.want {
				t.Errorf("VersionOf = %q, want %q", got, tt.want)
			}
		})
	}
}

// The line of the running test binary has the form of every line: the
// name, then a version or "(unknown version)", then at most the details.
// What the version is depends on how the test was built, so only the form
// is checked. Goes red if VersionLine is not one line or loses the name.
func TestVersionLineForm(t *testing.T) {
	form := regexp.MustCompile(`^termreader (v\S+|\(unknown version\))( \([^()\n]+\))?$`)
	if line := VersionLine(); !form.MatchString(line) {
		t.Errorf("VersionLine = %q, does not match %s", line, form)
	}
}
