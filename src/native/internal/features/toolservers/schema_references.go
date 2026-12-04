package toolservers

import (
	"net/url"
	"strconv"
	"strings"
)

// localReferenceProblem is why the local $ref graph of a schema cannot be validated safely, or "": a reference that is
// not a JSON pointer into the schema (an anchor, a dynamic or recursive reference), a pointer to nothing, or a cycle
// of references. Remote references are refused before this, and the validator never loads one.
func localReferenceProblem(root any) string {
	walker := referenceWalker{root: root, state: map[string]referenceState{}}
	if !walker.visit(root) {
		return walker.problem
	}
	return ""
}

type referenceState int

const (
	referenceVisiting referenceState = iota + 1
	referenceDone
)

// referenceWalker follows every local $ref depth first, coloring each pointer: a pointer met again while it is still
// being visited closes a cycle.
type referenceWalker struct {
	root    any
	state   map[string]referenceState
	problem string
}

func (w *referenceWalker) visit(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if key == "$dynamicRef" || key == "$recursiveRef" {
				w.problem = "the input schema uses a dynamic reference"
				return false
			}
			if reference, ok := child.(string); ok && key == "$ref" {
				if !w.follow(reference) {
					return false
				}
				continue
			}
			if !w.visit(child) {
				return false
			}
		}
	case []any:
		for _, child := range typed {
			if !w.visit(child) {
				return false
			}
		}
	}
	return true
}

func (w *referenceWalker) follow(reference string) bool {
	switch w.state[reference] {
	case referenceDone:
		return true
	case referenceVisiting:
		w.problem = "the input schema refers to itself in a cycle"
		return false
	}
	target, ok := resolveLocalPointer(w.root, reference)
	if !ok {
		w.problem = "the input schema has a reference it cannot resolve"
		return false
	}
	w.state[reference] = referenceVisiting
	if !w.visit(target) {
		return false
	}
	w.state[reference] = referenceDone
	return true
}

// resolveLocalPointer resolves "#" or "#/a/b" (RFC 6901, URL-escaped) inside root.
func resolveLocalPointer(root any, reference string) (any, bool) {
	fragment, ok := strings.CutPrefix(reference, "#")
	if !ok {
		return nil, false
	}
	fragment, err := url.PathUnescape(fragment)
	if err != nil {
		return nil, false
	}
	if fragment == "" {
		return root, true
	}
	if !strings.HasPrefix(fragment, "/") {
		return nil, false
	}
	current := root
	for _, token := range strings.Split(fragment[1:], "/") {
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		switch typed := current.(type) {
		case map[string]any:
			next, found := typed[token]
			if !found {
				return nil, false
			}
			current = next
		case []any:
			index, err := strconv.Atoi(token)
			if err != nil || index < 0 || index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}
	return current, true
}
