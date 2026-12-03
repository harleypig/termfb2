package config

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// setOption takes an option only through readerOptions, the list every
// check of the options reads (TestReaderOptionsEverywhere,
// TestSettingsListEveryOption). An option taken by name beside that list -
// the way options were added before there was one, a strings.EqualFold with
// the name in quotes, or a case of a switch - would be read from the file
// and missing from the message for an unknown option and from the settings
// screen, and those checks would stay green, as they never see it.
//
// Goes red if setOption names an option in a string literal: as an
// argument of strings.EqualFold, compared with ==, or as a case of a
// switch. An option taken some other way (a map, a function of its own)
// is not seen. The format of the message for an unknown option is a literal too
// and is not an option's name; it is passed to report, which this test
// does not look at. Goes red as well if setOption is not found in
// config.go, so that a move of it does not leave the test reading nothing.
func TestSetOptionTakesOptionsOnlyFromTheList(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "config.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	// "" is no option's name: setOption's own name == "" is the check for a
	// line without a name, and counting it made this test red on the code
	// it guards.
	isString := func(e ast.Expr) bool {
		lit, ok := e.(*ast.BasicLit)
		return ok && lit.Kind == token.STRING && lit.Value != `""`
	}

	found := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "setOption" {
			continue
		}
		found = true
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if ok && sel.Sel.Name == "EqualFold" {
					for _, arg := range n.Args {
						if isString(arg) {
							t.Errorf("setOption takes %s by name, beside readerOptions", arg.(*ast.BasicLit).Value)
						}
					}
				}
			case *ast.BinaryExpr:
				if n.Op == token.EQL && (isString(n.X) || isString(n.Y)) {
					t.Errorf("setOption compares a name with a literal, beside readerOptions")
				}
			case *ast.CaseClause:
				for _, e := range n.List {
					if isString(e) {
						t.Errorf("setOption has a case %s, beside readerOptions", e.(*ast.BasicLit).Value)
					}
				}
			}
			return true
		})
	}
	if !found {
		t.Fatal("no func setOption in config.go: this test reads nothing")
	}
}
