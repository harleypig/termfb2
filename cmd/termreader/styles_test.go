package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/harleypig/termreader/internal/testsupport"
)

// -styles prints the looks of the worked example of #190, the lines that
// use them and that nothing was passed over, and ends without the reader.
// Falsifiers: the option not wired (usage error), a line or a stretch of
// the example missing from the printout.
func TestStylesPrintout(t *testing.T) {
	path := testsupport.TempFile(t, "example.epub", testsupport.BuildKind(t, "epub-style-example").Data)
	var stdout, stderr bytes.Buffer
	code := runTo([]string{"-styles", path}, &stdout, &stderr, nil)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"(EPUB)\n",
		`"Dear Mina, the Demeter came in last night."` + "\n     block: italic, indent 1em, space above 1em, left 2.5em, right 2.5em [style ",
		`     "Demeter": upright [style `,
		"] (mark: italic)\n",
		`     "last night": small capitals, not bold [style `,
		"] (mark: bold)\n",
		`"Title, for screen readers only."` + "\n     block: indent 1em, left out [style ",
		`     "Ping.": colour #33aa77, face monospace [style `,
		"blockquote.letter i (OEBPS/example.css)",
		"\nPassed over: nothing\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the printout has no %q:\n%s", want, out)
		}
	}
}

// -styles takes one book and nothing else.
func TestStylesUsage(t *testing.T) {
	for _, args := range [][]string{{"-styles"}, {"-styles", "a.epub", "b.epub"}, {"-styles", "-add", "a.epub"}} {
		var stdout, stderr bytes.Buffer
		if code := runTo(args, &stdout, &stderr, nil); code != exitUsage {
			t.Errorf("%q: exit %d, want %d", args, code, exitUsage)
		}
		if !strings.Contains(stderr.String(), "-styles takes one book") {
			t.Errorf("%q: %s", args, stderr.String())
		}
	}
}
