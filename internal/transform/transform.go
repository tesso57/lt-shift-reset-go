// Package transform rewrites cc.Reset / cc.Shift call sites into inline
// CPS transformations. See docs/shift-reset-ast-transform.md for the design.
package transform

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
)

// RewriteFile reads a Go source file, applies the cc.Reset / cc.Shift
// transformation, and returns the rewritten source. The boolean is true
// when the file actually contained transformable call sites.
func RewriteFile(path string) ([]byte, bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	return RewriteSource(path, src)
}

// RewriteSource is the in-memory equivalent of RewriteFile.
func RewriteSource(filename string, src []byte) ([]byte, bool, error) {
	if !bytes.Contains(src, []byte("cc.")) {
		return nil, false, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, false, err
	}
	changed, err := rewriteFile(file)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", filename, err)
	}
	if !changed {
		return nil, false, nil
	}
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, file); err != nil {
		return nil, false, err
	}
	// Re-format to normalize whitespace around synthesized nodes
	// (which carry no position info and confuse the printer's heuristics).
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		// Fall back to unformatted output if format.Source rejects it;
		// emit the original so the user can see what we produced.
		return buf.Bytes(), true, nil
	}
	return formatted, true, nil
}

func rewriteFile(file *ast.File) (bool, error) {
	var changed bool
	var firstErr error

	ast.Inspect(file, func(n ast.Node) bool {
		if firstErr != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || !isCCSelector(call.Fun, "Reset") {
			return true
		}
		if err := rewriteReset(call); err != nil {
			firstErr = err
			return false
		}
		changed = true
		return true
	})
	return changed, firstErr
}

func isCCSelector(expr ast.Expr, name string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	return pkg.Name == "cc" && sel.Sel.Name == name
}

func rewriteReset(reset *ast.CallExpr) error {
	if len(reset.Args) != 1 {
		return fmt.Errorf("cc.Reset expects 1 argument, got %d", len(reset.Args))
	}
	fl, ok := reset.Args[0].(*ast.FuncLit)
	if !ok {
		return fmt.Errorf("cc.Reset argument must be a function literal")
	}
	if fl.Type.Params != nil && len(fl.Type.Params.List) != 0 {
		return fmt.Errorf("cc.Reset func literal must take no parameters")
	}
	if fl.Type.Results == nil || len(fl.Type.Results.List) != 1 {
		return fmt.Errorf("cc.Reset func literal must return exactly one value")
	}
	if fl.Body == nil || len(fl.Body.List) == 0 {
		return nil
	}
	if len(fl.Body.List) != 1 {
		return fmt.Errorf("MVP: cc.Reset body must be a single return statement")
	}
	ret, ok := fl.Body.List[0].(*ast.ReturnStmt)
	if !ok {
		return fmt.Errorf("MVP: cc.Reset body must be a return statement")
	}
	if len(ret.Results) != 1 {
		return fmt.Errorf("MVP: cc.Reset return must have exactly one expression")
	}

	returnType := fl.Type.Results.List[0].Type
	stmts, err := transformReturnExpr(ret.Results[0], returnType)
	if err != nil {
		return err
	}
	if stmts == nil {
		return nil
	}
	fl.Body.List = stmts
	return nil
}

// transformReturnExpr rewrites `return expr` (where expr contains exactly one
// cc.Shift call) into a sequence of statements:
//
//	__cctmpN := <hoisted side-effecting subexpression>   // zero or more
//	__cc_k := func(__cc_v A) T { return E[__cc_v] }
//	return <shiftBody>(__cc_k)
func transformReturnExpr(expr ast.Expr, returnType ast.Expr) ([]ast.Stmt, error) {
	if n := countShifts(expr); n > 1 {
		return nil, fmt.Errorf("MVP: exactly one cc.Shift per cc.Reset is supported, found %d", n)
	}
	shiftCall, parents, err := findShift(expr)
	if err != nil {
		return nil, err
	}
	if shiftCall == nil {
		return nil, nil
	}
	if len(shiftCall.Args) != 1 {
		return nil, fmt.Errorf("cc.Shift expects 1 argument, got %d", len(shiftCall.Args))
	}
	shiftBody := shiftCall.Args[0]
	fl, ok := shiftBody.(*ast.FuncLit)
	if !ok {
		return nil, fmt.Errorf("cc.Shift argument must be a function literal")
	}
	if fl.Type.Params == nil || len(fl.Type.Params.List) != 1 {
		return nil, fmt.Errorf("cc.Shift's func literal must take exactly one parameter (k)")
	}
	kField := fl.Type.Params.List[0]
	kFuncType, ok := kField.Type.(*ast.FuncType)
	if !ok {
		return nil, fmt.Errorf("cc.Shift's k parameter must be func(A) T")
	}
	if kFuncType.Params == nil || len(kFuncType.Params.List) != 1 {
		return nil, fmt.Errorf("k's function type must have exactly one parameter")
	}
	aType := kFuncType.Params.List[0].Type

	var hoistStmts []ast.Stmt
	tmpCount := 0
	for i := len(parents) - 1; i >= 0; i-- {
		bin, ok := parents[i].(*ast.BinaryExpr)
		if !ok {
			return nil, fmt.Errorf("MVP: only BinaryExpr parents supported, got %T", parents[i])
		}
		if !isSupportedBinaryOp(bin.Op) {
			return nil, fmt.Errorf("MVP: operator %s is not supported", bin.Op)
		}
		var child ast.Node
		if i == 0 {
			child = shiftCall
		} else {
			child = parents[i-1]
		}
		switch {
		case bin.X == child:
			// shift is on the left side of this +; bin.Y runs after shift
			// and stays in k's body (captured by closure).
		case bin.Y == child:
			// shift is on the right; bin.X runs before, hoist if side-effecting.
			if shouldHoist(bin.X) {
				tmpCount++
				name := fmt.Sprintf("__cctmp%d", tmpCount)
				hoistStmts = append(hoistStmts, &ast.AssignStmt{
					Lhs: []ast.Expr{ast.NewIdent(name)},
					Tok: token.DEFINE,
					Rhs: []ast.Expr{bin.X},
				})
				bin.X = ast.NewIdent(name)
			}
		default:
			return nil, fmt.Errorf("internal: parent's child mismatch")
		}
	}

	vIdent := ast.NewIdent("__cc_v")
	var kBody ast.Expr
	if len(parents) == 0 {
		kBody = vIdent
	} else {
		bin := parents[0].(*ast.BinaryExpr)
		switch {
		case bin.X == shiftCall:
			bin.X = vIdent
		case bin.Y == shiftCall:
			bin.Y = vIdent
		default:
			return nil, fmt.Errorf("internal: shift not found in innermost parent")
		}
		kBody = expr
	}

	kFunc := &ast.FuncLit{
		Type: &ast.FuncType{
			Params: &ast.FieldList{
				List: []*ast.Field{{Names: []*ast.Ident{vIdent}, Type: aType}},
			},
			Results: &ast.FieldList{
				List: []*ast.Field{{Type: returnType}},
			},
		},
		Body: &ast.BlockStmt{
			List: []ast.Stmt{
				&ast.ReturnStmt{Results: []ast.Expr{kBody}},
			},
		},
	}
	kIdent := ast.NewIdent("__cc_k")
	kAssign := &ast.AssignStmt{
		Lhs: []ast.Expr{kIdent},
		Tok: token.DEFINE,
		Rhs: []ast.Expr{kFunc},
	}
	finalReturn := &ast.ReturnStmt{
		Results: []ast.Expr{
			&ast.CallExpr{Fun: shiftBody, Args: []ast.Expr{kIdent}},
		},
	}
	return append(hoistStmts, kAssign, finalReturn), nil
}

// findShift walks expr looking for the unique cc.Shift call. The returned
// parents slice is innermost-first; an empty slice means cc.Shift is expr
// itself. MVP only descends into BinaryExpr and ParenExpr.
func findShift(root ast.Expr) (*ast.CallExpr, []ast.Expr, error) {
	var found *ast.CallExpr
	var foundPath []ast.Expr
	var stack []ast.Expr

	var visit func(e ast.Expr)
	visit = func(e ast.Expr) {
		if found != nil {
			return
		}
		if call, ok := e.(*ast.CallExpr); ok && isCCSelector(call.Fun, "Shift") {
			found = call
			foundPath = append([]ast.Expr(nil), stack...)
			return
		}
		stack = append(stack, e)
		defer func() { stack = stack[:len(stack)-1] }()

		switch n := e.(type) {
		case *ast.BinaryExpr:
			visit(n.X)
			if found != nil {
				return
			}
			visit(n.Y)
		case *ast.ParenExpr:
			visit(n.X)
		}
	}
	visit(root)
	for i, j := 0, len(foundPath)-1; i < j; i, j = i+1, j-1 {
		foundPath[i], foundPath[j] = foundPath[j], foundPath[i]
	}
	return found, foundPath, nil
}

// countShifts counts cc.Shift call sites anywhere inside root, even in
// positions MVP does not support, so unsupported nestings are caught
// rather than silently dropped.
func countShifts(root ast.Expr) int {
	var n int
	ast.Inspect(root, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && isCCSelector(call.Fun, "Shift") {
			n++
		}
		return true
	})
	return n
}

func shouldHoist(e ast.Expr) bool {
	switch e.(type) {
	case *ast.BasicLit, *ast.Ident:
		return false
	}
	return true
}

// isSupportedBinaryOp reports whether the binary operator can appear on the
// path from cc.Shift up to the return root. Short-circuit operators (&&, ||)
// are excluded because their right operand only evaluates conditionally,
// which complicates how the continuation captures the surrounding context.
func isSupportedBinaryOp(op token.Token) bool {
	switch op {
	case token.LAND, token.LOR:
		return false
	}
	return true
}
