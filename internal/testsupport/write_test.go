package testsupport

import (
	"os"
	"path/filepath"
	"testing"
)

// writeKindsEnv names the variable that holds the directory TestWriteKinds
// writes the books to.
const writeKindsEnv = "TERMREADER_WRITE_KINDS"

// TestWriteKinds writes a book of every kind to a file, for a person to
// open by hand or to take as the seed of a fuzz test (#160): the kind
// called name to <dir>/<name>/ under the name its builder gives it, which
// is what the program reads it by. It runs only when the variable names a
// directory, by its absolute path, and -run picks kinds by their subtests:
//
//	TERMREADER_WRITE_KINDS=/tmp/books go test -run 'TestWriteKinds/^epub-cut' ./internal/testsupport
//
// Goes red if a kind cannot be written; that the file holds the kind is
// what the other tests here check.
func TestWriteKinds(t *testing.T) {
	dir := os.Getenv(writeKindsEnv)
	if dir == "" {
		t.Skipf("writes the test books to files: set %s to a directory to run it", writeKindsEnv)
	}
	// go test runs in the directory of the package, not where it is called
	if !filepath.IsAbs(dir) {
		t.Fatalf("%s=%s: name the directory by its absolute path", writeKindsEnv, dir)
	}
	for _, k := range Kinds {
		t.Run(k.Name, func(t *testing.T) {
			built := BuildKind(t, k.Name)
			path := WriteFile(t, filepath.Join(dir, k.Name, built.Name), built.Data)
			t.Logf("%s: %d bytes", path, len(built.Data))
		})
	}
}
