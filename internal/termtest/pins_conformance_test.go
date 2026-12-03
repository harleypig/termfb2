package termtest

// No build tag: this test reads the terminal tests as source and needs no
// terminal, so it runs in every `go test ./...`, on every system, and reads
// the files of every system (the parser does not look at build tags).

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Every function of the terminal tests that gives a session its terminal
// (an assignment to a field "term", as Start does with s.term = term) also
// calls pinUnspaced, the one place that pins the settings a test is not
// about (#187). Start and StartShell do; a test that builds a session by
// hand must too.
//
// Why: TestStartupRedirectedInAConsole builds its Session by hand on
// Windows only, missed the pin of the space between paragraphs, and failed
// in CI alone (#206). A conformance test on Linux sees that file too.
//
// It goes red for a function that sets a field named term and has no call
// to pinUnspaced anywhere in its body. What it cannot see: a pinUnspaced
// that is called with another directory than the session's, or only on a
// branch the test does not take (Start calls it unless Options.Spaced, on
// purpose); a terminal kept in a field of another name, or started and
// used without a Session at all; and a setting that ought to be pinned but
// is not in unspacedSettings. The floor below makes sure it read the
// functions it is about: Start, StartShell, and the hand-built session of
// TestStartupRedirectedInAConsole.
func TestEverySessionWithATerminalPinsTheSettings(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var setters []string
	for _, name := range files {
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if !setsTerm(fn.Body) {
				continue
			}
			setters = append(setters, fn.Name.Name)
			if !callsPin(fn.Body) {
				t.Errorf("%s: %s gives a session its terminal without calling pinUnspaced: start it through Start or StartShell, or pin the settings as they do",
					fset.Position(fn.Pos()), fn.Name.Name)
			}
		}
	}

	for _, want := range []string{"Start", "StartShell", "TestStartupRedirectedInAConsole"} {
		if !slices.Contains(setters, want) {
			t.Errorf("%s was not found among the functions that give a session its terminal (%s): the test no longer reads what it is about",
				want, strings.Join(setters, ", "))
		}
	}
}

// setsTerm tells whether a function body assigns to a field named term, or
// fills one in a composite literal.
func setsTerm(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "term" {
					found = true
				}
			}
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok && key.Name == "term" {
				found = true
			}
		}
		return !found
	})
	return found
}

// callsPin tells whether a function body calls pinUnspaced.
func callsPin(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "pinUnspaced" {
				found = true
			}
		}
		return !found
	})
	return found
}
