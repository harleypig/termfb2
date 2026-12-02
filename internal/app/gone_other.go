//go:build !windows

package app

// nameInvalid is the error the system reports for a path it rejects as a
// name, if it has one apart from "does not exist"; nil where it has none.
var nameInvalid error
