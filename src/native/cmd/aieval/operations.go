package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"

	"github.com/pablopunk/nvm/native/internal/ext/program"
)

// callsExpectedOperation parses the program as run_program would stage it and looks for a call of one of the expected
// methods directly on ctx.<accessor>(), so comments, strings and other services never count.
func callsExpectedOperation(prompt evalPrompt, code string) bool {
	prepared, err := program.Prepare(code)
	if err != nil {
		return false
	}
	file, err := parser.ParseFile(token.NewFileSet(), "program.go", prepared.Source, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && isExpectedOperationCall(prompt, call) {
			found = true
		}
		return !found
	})
	return found
}

func isExpectedOperationCall(prompt evalPrompt, call *ast.CallExpr) bool {
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !slices.Contains(prompt.methods, method.Sel.Name) {
		return false
	}
	return isAccessorCallOnContext(method.X, prompt.accessor)
}

func isAccessorCallOnContext(expression ast.Expr, accessor string) bool {
	call, ok := expression.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != accessor {
		return false
	}
	receiver, ok := selector.X.(*ast.Ident)
	return ok && receiver.Name == "ctx"
}
