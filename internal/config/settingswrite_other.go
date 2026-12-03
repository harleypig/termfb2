//go:build !windows

package config

// renameInUse is empty: here a rename onto a file another process has open
// works, and one that fails fails for good.
var renameInUse []error
