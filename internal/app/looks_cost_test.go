package app

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"

	cf "github.com/harleypig/termreader/internal/config"
	fbutils "github.com/harleypig/termreader/internal/fb2text"
	"github.com/harleypig/termreader/internal/testsupport"
)

// openAllocs returns the bytes allocated to read the book at path, with or
// without the form of its styles, and format it at width as a session with
// conf does, with the book and its rows.
func openAllocs(t *testing.T, path string, looks bool, conf cf.Config, width int) (uint64, *Book, []fbutils.Row) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	book, err := ReadBookLooks(path, looks)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{conf: conf}
	rows, err := s.formatRows(book, width)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc, book, rows
}

// A large EPUB book that says nothing of its styles - no stylesheet, no
// <style>, no style attribute - costs with the looks part on what it costs
// with it off: the same rows and stretches, no second copy of its marks,
// and the bytes allocated to read and format it within 1% of the looks-off
// path. The slack is for the few hundred bytes of the empty table the read
// starts and of what is kept of it; the form of the lines, read for such a
// book, allocated 64% more than the looks-off path here (measured
// 2026-12-04), so it cannot hide in it.
//
// Falsifier: the documents read with the form though they say nothing of
// their styles (ParseBookContentsStyles not lean), or marks kept for lines
// whose looks are those of their tags.
func TestLooksPlainBookCostsWhatOffCosts(t *testing.T) {
	var body strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&body, "<p>Paragraph %d, with <i>a word</i> and <b>another</b> and <u>a third</u>.</p>\n", i)
	}
	data := testsupport.Bodies(t, testsupport.OPFMetadata(testsupport.SampleBook(t, testsupport.Latin)), body.String(), body.String())
	path := testsupport.TempFile(t, "plain.epub", data)

	var on cf.Config
	offBytes, off, offRows := openAllocs(t, path, false, on, 78)
	onBytes, looked, onRows := openAllocs(t, path, true, on, 78)
	if looked.form == nil {
		t.Fatal("read without the form")
	}
	if looked.looked != nil {
		t.Errorf("marks kept for %d lines, want none", len(looked.looked))
	}
	if !reflect.DeepEqual(onRows, offRows) {
		t.Error("the rows differ with the looks part on")
	}
	_, offStyles := shownBook(t, on, off, 78)
	_, onStyles := shownBook(t, on, looked, 78)
	if !reflect.DeepEqual(onStyles, offStyles) {
		t.Error("the stretches differ with the looks part on")
	}
	if limit := offBytes + offBytes/100; onBytes > limit {
		t.Errorf("allocated %d bytes with the looks part on, %d off: more than 1%% more", onBytes, offBytes)
	}
}

// A book whose stylesheet changes the looks of some lines keeps marks for
// those lines only: a line its stylesheet restates the looks of its tags
// for, or says nothing of, keeps its own marks and is drawn as with the
// part off. A stylesheet that takes a tag's look away gives its line marks
// that draw it plain. Falsifier: marks kept for every line (a copy of each),
// or a line whose looks differ drawn with its tags' marks.
func TestLooksKeepOnlyLinesThatDiffer(t *testing.T) {
	const css = `i { font-style: italic } .plain { font-style: normal } .u { text-decoration: underline }`
	doc := testsupport.Stylesheet(testsupport.XHTML("", `<p>Same <i>italic</i> words.</p>`+
		`<p>Taken <i class="plain">away</i> here.</p>`+
		`<p>Added <span class="u">underline</span> here.</p>`+
		`<p>Nothing at all.</p>`), "style.css")
	opf := testsupport.PackageOf(testsupport.OPFMetadata(testsupport.SampleBook(t, testsupport.Latin)), "ch1.xhtml")
	data := testsupport.OEBPS(t, opf, testsupport.Text("ch1.xhtml", doc), testsupport.Text("style.css", css))
	path := testsupport.TempFile(t, "some.epub", data)

	book, err := ReadBookLooks(path, true)
	if err != nil {
		t.Fatal(err)
	}
	kept := map[string]bool{}
	for i, l := range book.parsed {
		if l.Text != "" {
			kept[l.Text] = i < len(book.looked) && book.looked[i] != nil
		}
	}
	want := map[string]bool{"Same italic words.": false, "Taken away here.": true, "Added underline here.": true, "Nothing at all.": false}
	if !reflect.DeepEqual(kept, want) {
		t.Errorf("marks kept %v, want %v", kept, want)
	}

	var on cf.Config
	rows, styles := shownBook(t, on, book, 60)
	drawn := map[string]int{}
	for i, r := range rows {
		drawn[strings.TrimSpace(r.Text)] = len(styles[i])
	}
	for text, n := range map[string]int{"Same italic words.": 1, "Taken away here.": 0, "Added underline here.": 1, "Nothing at all.": 0} {
		if drawn[text] != n {
			t.Errorf("%q drawn with %d stretches, want %d", text, drawn[text], n)
		}
	}
}
