package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"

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

// isAccessorCallOnContext reports whether expression is ctx.<accessor>(), following a chained accessor such as
// Desktop().Files back to ctx one call at a time.
func isAccessorCallOnContext(expression ast.Expr, accessor string) bool {
	steps := strings.Split(accessor, "().")
	for index := len(steps) - 1; index >= 0; index-- {
		call, ok := expression.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return false
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != steps[index] {
			return false
		}
		expression = selector.X
	}
	receiver, ok := expression.(*ast.Ident)
	return ok && receiver.Name == "ctx"
}
