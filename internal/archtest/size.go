package archtest

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Limits from the project conventions.
const (
	maxFileLines     = 500
	maxTestFileLines = 1000
	maxFuncLines     = 60
	maxComplexity    = 15
)

// checkSizes returns one message per file or function over its limit.
// Generated files are ignored.
func checkSizes(root string) ([]string, error) {
	var bad []string
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		if isGenerated(f) {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		n, err := countLines(p)
		if err != nil {
			return err
		}
		limit := maxFileLines
		if strings.HasSuffix(p, "_test.go") {
			limit = maxTestFileLines
		}
		if n > limit {
			bad = append(bad, fmt.Sprintf("%s has %d lines, limit %d", rel, n, limit))
		}
		bad = append(bad, checkFuncs(fset, f, rel)...)
		return nil
	})
	return bad, err
}

func checkFuncs(fset *token.FileSet, f *ast.File, rel string) []string {
	var bad []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		lines := fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1
		if lines > maxFuncLines {
			bad = append(bad, fmt.Sprintf("%s: %s has %d lines, limit %d", rel, fn.Name.Name, lines, maxFuncLines))
		}
		if c := complexity(fn); c > maxComplexity {
			bad = append(bad, fmt.Sprintf("%s: %s has complexity %d, limit %d", rel, fn.Name.Name, c, maxComplexity))
		}
	}
	return bad
}

// complexity is the cyclomatic complexity: one plus every branch point.
func complexity(fn *ast.FuncDecl) int {
	c := 1
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			c++
		case *ast.CaseClause:
			if n.List != nil {
				c++
			}
		case *ast.CommClause:
			if n.Comm != nil {
				c++
			}
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				c++
			}
		}
		return true
	})
	return c
}

// isGenerated applies the standard "Code generated ... DO NOT EDIT." marker.
func isGenerated(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "// Code generated ") && strings.HasSuffix(c.Text, " DO NOT EDIT.") {
				return true
			}
		}
	}
	return false
}

func countLines(p string) (int, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n := 0
	s := bufio.NewScanner(f)
	for s.Scan() {
		n++
	}
	return n, s.Err()
}
