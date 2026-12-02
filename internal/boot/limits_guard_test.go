package boot

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

var limitReadOnlyChecks = map[string]string{ //nolint:gochecknoglobals // Immutable manifest; not runtime state.
	"org/service.go:Service.checkCreator":      "shared by CreateAllowed, a lock-free read for the console, and lockAndCheckCreator, which takes the user lock first",
	"device/service.go:Service.CreateAllowed":  "a read for the console's disabled reason; it saves nothing, so it needs no lock",
	"project/service.go:Service.CreateAllowed": "a read for the console's disabled reason; it saves nothing, so it needs no lock",
}

var uncountedSaves = map[string]string{ //nolint:gochecknoglobals // Immutable manifest; not runtime state.
	"org/service.go:Service.adoptSingleton":           "bootstraps the system org's owner, which no membership limit counts",
	"org/service.go:Service.insertSingleton":          "bootstraps the system org's owner, which no membership limit counts",
	"boot/shims.go:orgStoreForInvite.SaveMembership":  "an adapter; AcceptWorkflow.join runs the join check before calling it",
	"boot/shims.go:orgStoreForOnboard.SaveMembership": "an adapter; OnboardWorkflow.acceptInvite runs the join check before calling it",
	"project/service.go:Service.ensureSystem":         "adopts the system project, which no project limit counts",
	"project/service.go:Service.Rename":               "renames an existing project; no row is added",
	"invite/accept.go:AcceptWorkflow.Execute":         "marks an accepted invite used; join runs the seat and join checks for the membership it adds",
}

var limitChecks = map[string]bool{ //nolint:gochecknoglobals // Immutable allowlist; not runtime state.
	"checkDeviceLimit": true, "checkProjectLimit": true, "checkSeats": true,
	"checkJoin": true, "CheckJoin": true, "lockAndCheckCreator": true,
}

func walkFuncs(t *testing.T, visit func(key string, fset *token.FileSet, fn *ast.FuncDecl)) {
	t.Helper()
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("..", path)
		if d.IsDir() && (rel == "limits" || rel == "testutil") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				visit(filepath.ToSlash(rel)+":"+funcKey(fn), fset, fn)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestEveryLimitedSaveRunsInAUnitOfWork scans every limit check outside internal/limits. SECURITY: a check must follow a Lock in the same function, and Lock refuses to run outside a unit of work, so two concurrent creates cannot both pass.
func TestEveryLimitedSaveRunsInAUnitOfWork(t *testing.T) {
	found := 0
	used := map[string]bool{}
	walkFuncs(t, func(key string, fset *token.FileSet, fn *ast.FuncDecl) {
		checkAt, lockAt := callPositions(fn.Body)
		if checkAt == token.NoPos {
			return
		}
		found++
		if _, ok := limitReadOnlyChecks[key]; ok {
			used[key] = true
			return
		}
		if lockAt == token.NoPos || lockAt > checkAt {
			t.Errorf("%s: %s checks a limit without a Lock before it; the check races a concurrent create", fset.Position(checkAt), key)
		}
	})
	if found == 0 {
		t.Fatal("no limit check found; the guard would pass vacuously")
	}
	for key := range limitReadOnlyChecks {
		if !used[key] {
			t.Errorf("limitReadOnlyChecks lists %q but it checks no limit any more; remove the entry", key)
		}
	}
}

// TestLimitsGuard_EveryCountedSaveChecks scans every save that adds a counted row: a membership, a pending invite, a project, a device. SECURITY: the function that saves must run a limit check itself, so a new create path cannot skip the limit by calling the store directly.
func TestLimitsGuard_EveryCountedSaveChecks(t *testing.T) {
	found := 0
	used := map[string]bool{}
	walkFuncs(t, func(key string, fset *token.FileSet, fn *ast.FuncDecl) {
		saveAt := countedSave(key, fn.Body)
		if saveAt == token.NoPos {
			return
		}
		found++
		if _, ok := uncountedSaves[key]; ok {
			used[key] = true
			return
		}
		if !callsLimitCheck(fn.Body) {
			t.Errorf("%s: %s adds a counted row without a limit check in the same function", fset.Position(saveAt), key)
		}
	})
	if found < 5 {
		t.Fatalf("found %d counted saves; the scan no longer sees the create paths", found)
	}
	for key := range uncountedSaves {
		if !used[key] {
			t.Errorf("uncountedSaves lists %q but it saves no counted row any more; remove the entry", key)
		}
	}
}

func funcKey(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	t := fn.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name + "." + fn.Name.Name
	}
	return fn.Name.Name
}

func countedSave(key string, body *ast.BlockStmt) token.Pos {
	at := token.NoPos
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || at != token.NoPos {
			return at == token.NoPos
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch {
		case sel.Sel.Name == "SaveMembership":
			at = call.Pos()
		case sel.Sel.Name == "Save" && isRecv(sel, "invites"):
			at = call.Pos()
		case sel.Sel.Name == "Save" && isRecv(sel, "store") && strings.HasPrefix(key, "project/"):
			at = call.Pos()
		case sel.Sel.Name == "Save" && isRecv(sel, "store") && strings.HasPrefix(key, "device/") && len(call.Args) == 3 && isZero(call.Args[2]):
			at = call.Pos()
		}
		return true
	})
	return at
}

func isRecv(sel *ast.SelectorExpr, field string) bool {
	inner, ok := sel.X.(*ast.SelectorExpr)
	return ok && inner.Sel.Name == field
}

func isZero(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Value == "0"
}

func callsLimitCheck(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		var name string
		switch f := call.Fun.(type) {
		case *ast.SelectorExpr:
			name = f.Sel.Name
		case *ast.Ident:
			name = f.Name
		}
		if limitChecks[name] {
			found = true
		}
		return !found
	})
	return found
}

func callPositions(body *ast.BlockStmt) (checkAt, lockAt token.Pos) {
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch {
		case sel.Sel.Name == "Check" && len(call.Args) >= 2 && isLimitsKey(call.Args[1]):
			if checkAt == token.NoPos {
				checkAt = call.Pos()
			}
		case sel.Sel.Name == "Lock" && lockAt == token.NoPos:
			lockAt = call.Pos()
		}
		return true
	})
	return checkAt, lockAt
}

func isLimitsKey(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "limits"
}
