package bundle

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// DeclaredFunctions names the top-level functions of the folder's Go source, without running it. It returns nil when a
// file cannot be read or parsed, so a caller never decides anything from a partial answer.
func DeclaredFunctions(files platform.FS, dir string) map[string]bool {
	entries, err := files.ReadDir(dir)
	if err != nil {
		return nil
	}
	sources := map[string][]byte{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !isSourceFile(name) {
			continue
		}
		data, err := files.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil
		}
		sources[name] = data
	}
	return declaredIn(sources)
}

// Declares reports whether the bundle's source has a top-level function named function, read without running it, so
// it answers even for a source that no longer compiles. A source that does not parse declares nothing.
func (b Bundle) Declares(function string) bool {
	return declaredIn(b.Sources)[function]
}

func declaredIn(sources map[string][]byte) map[string]bool {
	declared := map[string]bool{}
	for name, data := range sources {
		if !isSourceFile(name) {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, data, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		for _, decl := range file.Decls {
			if function, ok := decl.(*ast.FuncDecl); ok && function.Recv == nil {
				declared[function.Name.Name] = true
			}
		}
	}
	return declared
}

func isSourceFile(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}
