package boot

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sessionPkg = "altalune.id/openwa/internal/platform/session"

// SECURITY: the system principal holds every mintable scope in its org, so only the stdio entry may mint it and only the packages that model or record it may name its source.
func TestSourceSystem_OnlyInAllowedFiles(t *testing.T) {
	root := filepath.Join("..", "..")
	allowedDirs := []string{
		filepath.Join(root, "internal", "platform", "session"),
		filepath.Join(root, "internal", "platform", "audit"),
	}
	allowedFile := filepath.Join(root, "internal", "boot", "mcp_stdio.go")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == "vendor" || (strings.HasPrefix(name, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || path == allowedFile || slices.Contains(allowedDirs, filepath.Dir(path)) {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		pkg := importName(f, sessionPkg)
		if callsPkgFunc(f, pkg, "System", "SourceSystem") {
			t.Errorf("%s names session.System or session.SourceSystem; only the stdio entry and the session and audit packages may", path)
		}
		if convertsToSource(f, pkg) {
			t.Errorf("%s converts a value to session.Source; only the stdio entry and the session and audit packages may build a source", path)
		}
		if usesSystemLiteralAsSource(f) {
			t.Errorf("%s uses the literal \"system\" as a Source; only the stdio entry and the session and audit packages may", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func importName(f *ast.File, path string) string {
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, `"`) != path {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return path[strings.LastIndex(path, "/")+1:]
	}
	return ""
}

func callsPkgFunc(node ast.Node, pkg string, funcs ...string) bool {
	if pkg == "" {
		return false
	}
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return !found
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg && slices.Contains(funcs, sel.Sel.Name) {
			found = true
		}
		return !found
	})
	return found
}

func convertsToSource(node ast.Node, pkg string) bool {
	if pkg == "" {
		return false
	}
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Source" {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
				found = true
			}
		}
		return !found
	})
	return found
}

func usesSystemLiteralAsSource(node ast.Node) bool {
	isSystem := func(e ast.Expr) bool {
		lit, ok := e.(*ast.BasicLit)
		return ok && lit.Kind == token.STRING && strings.Trim(lit.Value, "`\"") == "system"
	}
	isSource := func(e ast.Expr) bool {
		switch v := e.(type) {
		case *ast.Ident:
			return v.Name == "Source"
		case *ast.SelectorExpr:
			return v.Sel.Name == "Source"
		}
		return false
	}
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.KeyValueExpr:
			found = found || (isSource(v.Key) && isSystem(v.Value))
		case *ast.AssignStmt:
			for i, lhs := range v.Lhs {
				if i < len(v.Rhs) && isSource(lhs) && isSystem(v.Rhs[i]) {
					found = true
				}
			}
		case *ast.BinaryExpr:
			found = found || (isSource(v.X) && isSystem(v.Y)) || (isSystem(v.X) && isSource(v.Y))
		}
		return !found
	})
	return found
}
