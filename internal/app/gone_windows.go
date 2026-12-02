package app

import "syscall"

// nameInvalid is ERROR_INVALID_NAME, which Windows reports for a path it
// rejects: a character or a name a Windows file name cannot have, which a
// record made on another system may hold. The syscall package does not
// export it.
var nameInvalid error = syscall.Errno(123)
