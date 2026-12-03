package sourcecheck

import (
	"go/ast"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// ShellActionRule is the rule for a declarative shell-exec action, which the host runs under the shell gate like a
// Desktop().Shell() call. It has no call path: the source builds the action.
func ShellActionRule() Rule {
	return Rule{Path: []string{"api.Action{Kind: api.ActionShellExec}"}, Capability: api.CapabilityShell}
}

// shellActionName returns how the file first builds a declarative shell-exec action: a ShellCommand value, or
// ActionShellExec given as an action's Kind. Naming the types without building one, as a field or a comparison does,
// is not a use. A kind spelled as a raw string is left to the runtime gate, which refuses it.
func shellActionName(file *ast.File) (string, bool) {
	var found string
	ast.Inspect(file, func(node ast.Node) bool {
		if found == "" {
			found = shellActionBuiltBy(node)
		}
		return found == ""
	})
	return found, found != ""
}

func shellActionBuiltBy(node ast.Node) string {
	switch n := node.(type) {
	case *ast.CompositeLit:
		if name, ok := apiSelector(n.Type, "ShellCommand"); ok {
			return name + "{}"
		}
	case *ast.KeyValueExpr:
		if isKindKey(n.Key) {
			if name, ok := apiSelector(n.Value, "ActionShellExec"); ok {
				return "Kind: " + name
			}
		}
	case *ast.AssignStmt:
		for i, target := range n.Lhs {
			if i < len(n.Rhs) && isKindField(target) {
				if name, ok := apiSelector(n.Rhs[i], "ActionShellExec"); ok {
					return "Kind = " + name
				}
			}
		}
	}
	return ""
}

// apiSelector reports whether expr is pkg.name for an imported package, and returns it as written.
func apiSelector(expr ast.Expr, name string) (string, bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != name {
		return "", false
	}
	pkg, isPackage := selector.X.(*ast.Ident)
	if !isPackage {
		return "", false
	}
	return pkg.Name + "." + name, true
}

func isKindKey(expr ast.Expr) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == "Kind"
}

func isKindField(expr ast.Expr) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	return ok && selector.Sel.Name == "Kind"
}
