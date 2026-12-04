package codemode

import (
	"slices"
	"strings"
)

// indexedAPI is the api reference of a service the model needs for some requests only, so it rides in the capability
// index instead of every request. reference is generated from the api package; the index shows only what the gate lets
// a program use.
type indexedAPI struct {
	reference string
	// readableFields are, per struct type, the json fields the gate hands a program. Fields it strips are left out.
	readableFields map[string][]string
	// sections, when set, are the only types shown: the ones the gate's allowed methods use, for a service whose other
	// methods reach many types a program never sees.
	sections []string
}

// indexedAPIs are the services, by accessor, whose api reference the index carries.
func indexedAPIs() map[string]indexedAPI {
	return map[string]indexedAPI{
		"Clipboard":   {reference: clipboardAPI, readableFields: map[string][]string{"ClipboardEntry": clipboardEntryFieldsAProgramReads}},
		"Palette":     {reference: paletteSubset},
		filesAccessor: {reference: filesAPI, sections: []string{"Files", "FileRef"}},
		appsAccessor:  {reference: appsAPI, sections: []string{"Apps", "App", "QuitResult"}},
		windowsAccessor: {reference: windowsAPI, sections: []string{"WindowManagement", "WindowQuery", "WindowInfo",
			"WindowHandle", "Rect", "DisplayInfo", "WindowLayout", "LayoutKind", "ExactFrame", "Dimension",
			"WindowManagementOptions", "Edges", "ApplyResult", "FocusResult"}},
	}
}

// staticAPIAccessors are the accessors of the guided services whose api reference rides in every request, the subset go
// generate renders into apiSubset.
func staticAPIAccessors() []string {
	var accessors []string
	for _, accessor := range guidedAccessors() {
		if _, indexed := indexedAPIs()[accessor]; !indexed {
			accessors = append(accessors, accessor)
		}
	}
	return accessors
}

// gatedAPI is the reference of a guided service as the index shows it: of the type its accessor returns, only the methods
// the gate has rules for, and of each struct type, only the fields the gate hands a program. It is "" for a service whose
// reference rides in every request.
func gatedAPI(guide serviceGuide) string {
	api, indexed := indexedAPIs()[guide.accessor]
	if !indexed {
		return ""
	}
	allowed := map[string]bool{}
	for _, m := range methodsOf(guide.service) {
		allowed[m.method] = true
	}
	var gated strings.Builder
	var returned, section string
	for _, line := range strings.Split(strings.TrimSuffix(api.reference, "\n"), "\n") {
		if rest, isAccessor := strings.CutPrefix(line, "ctx."+guide.accessor+"() "); isAccessor {
			returned = rest
		}
		if name, isSection := strings.CutPrefix(line, "### "); isSection {
			section = name
		}
		if section == returned && !gateAllowsMethodLine(line, allowed) {
			continue
		}
		if section != "" && api.sections != nil && !slices.Contains(api.sections, section) {
			continue
		}
		if fields, limited := api.readableFields[section]; limited && !fieldLineIsReadable(line, fields) {
			continue
		}
		gated.WriteString(line + "\n")
	}
	return gated.String()
}

// gateAllowsMethodLine keeps every line of a method section but the methods the gate has no rule for.
func gateAllowsMethodLine(line string, allowed map[string]bool) bool {
	signature, isMethod := strings.CutPrefix(line, "- ")
	if !isMethod {
		return true
	}
	name, _, _ := strings.Cut(signature, "(")
	return allowed[name]
}

// fieldLineIsReadable keeps every line of a struct section but the fields a program never reads.
func fieldLineIsReadable(line string, fields []string) bool {
	name, _, isField := strings.Cut(line, ":")
	return !isField || strings.HasPrefix(line, "### ") || slices.Contains(fields, name)
}
