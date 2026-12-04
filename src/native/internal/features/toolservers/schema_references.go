package toolservers

import (
	"net/url"
	"strconv"
	"strings"
)

// localReferenceProblem is why the local $ref graph of a schema cannot be validated safely, or "": a reference that is
// not a JSON pointer into the schema (an anchor, a dynamic or recursive reference), a pointer to nothing, or a cycle of
// references that never steps into the instance, such as {"$ref":"#"}, which a validator would follow forever. A cycle
// that passes through a keyword applying to a part of the instance (properties, items and the like), such as a tree
// whose children refer back to the root, is valid recursion: it ends with the instance, whose depth validation bounds.
// Remote references are refused before this, and the validator never loads one.
func localReferenceProblem(root any) string {
	walker := referenceWalker{root: root, onPath: map[string]int{}, done: map[string]bool{}}
	if !walker.visit(root, 0) {
		return walker.problem
	}
	return ""
}

// instanceKeywords are the keywords whose subschemas apply to a part of the instance, one level down.
var instanceKeywords = map[string]bool{
	"properties": true, "patternProperties": true, "additionalProperties": true, "unevaluatedProperties": true,
	"propertyNames": true, "items": true, "prefixItems": true, "additionalItems": true, "unevaluatedItems": true,
	"contains": true,
}

// referenceWalker follows every local $ref depth first. level counts the instance keywords on the way down; a pointer met
// again at the level it is still being followed on closes a cycle that never steps into the instance.
type referenceWalker struct {
	root    any
	onPath  map[string]int
	done    map[string]bool
	problem string
}

func (w *referenceWalker) visit(value any, level int) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if key == "$dynamicRef" || key == "$recursiveRef" {
				w.problem = "the input schema uses a dynamic reference"
				return false
			}
			if reference, ok := child.(string); ok && key == "$ref" {
				if !w.follow(reference, level) {
					return false
				}
				continue
			}
			childLevel := level
			if instanceKeywords[key] {
				childLevel++
			}
			if !w.visit(child, childLevel) {
				return false
			}
		}
	case []any:
		for _, child := range typed {
			if !w.visit(child, level) {
				return false
			}
		}
	}
	return true
}

func (w *referenceWalker) follow(reference string, level int) bool {
	if w.done[reference] {
		return true
	}
	if followedAt, onPath := w.onPath[reference]; onPath {
		if followedAt == level {
			w.problem = "the input schema refers to itself in a cycle"
			return false
		}
		return true
	}
	target, ok := resolveLocalPointer(w.root, reference)
	if !ok {
		w.problem = "the input schema has a reference it cannot resolve"
		return false
	}
	w.onPath[reference] = level
	if !w.visit(target, level) {
		return false
	}
	delete(w.onPath, reference)
	w.done[reference] = true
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
