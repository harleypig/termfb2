package config

import "syscall"

// renameInUse are the errors Windows refuses a rename onto the settings
// file with while another process has that file open, as another save
// reading it: ERROR_ACCESS_DENIED and ERROR_SHARING_VIOLATION, which the
// syscall package does not export. Go opens a file without
// FILE_SHARE_DELETE, and a rename onto a file needs delete access to it.
var renameInUse = []error{syscall.ERROR_ACCESS_DENIED, syscall.Errno(32)}
