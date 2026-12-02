// Package termreader carries files of the root of the repository into the
// program. Go's embed reaches only files in or below a package's own
// directory, so this one-file package sits beside them.
package termreader

import _ "embed"

// ConfigExample is the text of termreader.conf.example: every option of the
// settings file, commented out and explained. The program writes it as a new
// settings file, so the file is the one of the version that wrote it.
//
//go:embed termreader.conf.example
var ConfigExample string
