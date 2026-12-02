//go:build terminal

package termtest

import (
	"os"
	"testing"
)

// shortFB2 is a book of three lines, which fits any window the tests use.
const shortFB2 = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
  <description>
    <title-info>
      <genre>prose</genre>
      <author><first-name>Ann</first-name><last-name>Short</last-name></author>
      <book-title>Three Lines</book-title>
      <lang>en</lang>
    </title-info>
  </description>
  <body>
    <section>
      <p>One.</p>
      <p>Two.</p>
      <p>Three.</p>
    </section>
  </body>
</FictionBook>
`

// A book that fits the window shows 100% in the title as soon as it is
// open, and "Done" in the library says the same at once (issue #112). It is
// completed only after a key has tried to move in it.
func TestBookThatFitsTheWindowIsDoneInTheLibrary(t *testing.T) {
	lib := newLibrary(t)
	path := lib.Path("short.fb2")
	if err := os.WriteFile(path, []byte(shortFB2), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Start(t, Options{Dir: lib.Dir, ConfDir: lib.ConfDir}, path)
	s.WaitTitle("[100%] [1/3] A.Short - Three Lines")

	v := s.OpenLibrary()
	if got := v.Row("Three Lines"); got == nil || got[libColDone] != "100%" {
		t.Errorf("row of the open book = %q, want Done 100%% as in the title", got)
	}
	if r := lib.Records()["short.fb2"]; r.Completed != "" || r.LineLast != 0 {
		t.Errorf("record = %+v, want line 0 and not completed before a key", r)
	}

	s.Press("F2")
	s.WaitTitle("[100%] [1/3] A.Short - Three Lines")
	s.Press("End")
	s.OpenLibrary()
	if r := lib.Records()["short.fb2"]; r.Completed == "" || r.LineLast != 0 {
		t.Errorf("record = %+v, want line 0 and completed after End", r)
	}
	s.LibraryQuit()
}
