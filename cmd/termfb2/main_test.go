package main

import (
	"testing"

	cf "github.com/harleypig/termfb2/internal/config"
)

func TestGetFilenameFromArgsWithoutArguments(t *testing.T) {
	// The test binary is started without positional arguments.
	if got := getFilenameFromArgs(&cf.Config{}); got != "" {
		t.Errorf("getFilenameFromArgs() = %q, want empty", got)
	}
}
