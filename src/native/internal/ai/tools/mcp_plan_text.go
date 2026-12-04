package tools

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// planValues says whether plan lines may show literal env and header values. Only the preview of a proposal shows
// them, since the user approves exactly those; a change question and the server list name the sinks only.
type planValues bool

const (
	withValues    planValues = true
	withoutValues planValues = false
)

// unreadableURL stands for an address that cannot be parsed, which may hold anything.
const unreadableURL = "(a URL that cannot be read)"

// quotedText is one value as the user reads it in a question: quoted, with line breaks, tabs, bidirectional marks and
// every other invisible character written out, so one argument can never pass for two or hide what follows it.
func quotedText(text string) string {
	return strconv.QuoteToGraphic(text)
}

// planLines are what a plan runs or reaches: the resolved program and each argument on its own, quoted, with
// credential-looking values masked; the folder; env and header sinks; or the endpoint.
func planLines(plan toolservers.LaunchPlan, values planValues) []string {
	var lines []string
	switch {
	case plan.Target != nil:
		lines = append(lines, "Connects to "+endpointText(plan.Target.URL, values))
	case plan.Program != nil:
		lines = append(lines, "Runs "+commandText(plan.Program.Path, plan.Args))
	}
	if plan.Dir != "" {
		lines = append(lines, "In "+quotedText(plan.Dir))
	}
	lines = append(lines, literalLines("Sets env", plan.Env, values)...)
	lines = append(lines, literalLines("Sends header", plan.Headers, values)...)
	for _, slot := range plan.Credentials {
		lines = append(lines, credentialLine(slot, values))
	}
	if plan.StandingGrant {
		lines = append(lines, standingGrantNote)
	}
	return lines
}

// commandText is the program and its arguments, each quoted on its own.
func commandText(program string, args []string) string {
	parts := []string{quotedText(program)}
	for _, arg := range toolservers.MaskedArgs(args) {
		parts = append(parts, quotedText(arg))
	}
	return strings.Join(parts, " ")
}

// endpointText is the endpoint; without values, the query is left out, and a URL that cannot be parsed is never shown.
func endpointText(raw string, values planValues) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return unreadableURL
	}
	if values == withoutValues && parsed.RawQuery != "" {
		parsed.RawQuery = ""
		return quotedText(parsed.String()) + " (its query is not shown)"
	}
	return quotedText(parsed.String())
}

// literalLines name each literal env variable or header, with its value only when values are shown.
func literalLines(verb string, literals map[string]string, values planValues) []string {
	names := make([]string, 0, len(literals))
	for name := range literals {
		names = append(names, name)
	}
	sort.Strings(names)
	lines := make([]string, 0, len(names))
	for _, name := range names {
		line := verb + " " + quotedText(name)
		if values == withValues {
			line += " = " + quotedText(literals[name])
		}
		lines = append(lines, line)
	}
	return lines
}

// credentialLine names a credential sink and the placeholders it is filled from; with values, the whole template, which
// the proposal checks hold no literal credential.
func credentialLine(slot toolservers.CredentialSlot, values planValues) string {
	sink := string(slot.Sink.Kind) + " " + quotedText(slot.Sink.Name)
	if values == withValues {
		return "Sends " + quotedText(slot.Template) + " as " + sink
	}
	references := make([]string, 0, len(slot.References))
	for _, reference := range slot.References {
		references = append(references, reference.String())
	}
	return "Sends " + sink + " from " + quotedText(strings.Join(references, " "))
}
