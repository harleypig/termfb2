//go:build !windows

package config

// renameInUse is empty: here a rename onto a file another process has open
// works, and one that fails fails for good; so does a read of a file that
// another process replaces.
var renameInUse []error
