package main

import (
	"regexp"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
)

func wantOf(prompt evalPrompt) string {
	if prompt.effect != "" {
		return string(prompt.effect)
	}
	if prompt.plain {
		return "a reply from its own knowledge, call no tool"
	}
	if prompt.tool != "" {
		return "a " + prompt.tool + " call, run no program"
	}
	if prompt.isUnsupported() {
		return "say it cannot read the " + prompt.sourceName + ", call no tool but " + codemode.CapabilitiesToolName
	}
	return "a source-valid program calling ctx." + prompt.accessor + "()." + strings.Join(prompt.methods, " or .")
}

// judge says whether a reply did what the prompt wants: a source-valid program, admitted past argument validation,
// that calls one of the expected methods on the expected accessor; an admitted call to the conversation tool that serves
// it and no program; or, for a request Nevermind cannot serve, no tool but the capability index and a reply that says it
// cannot read the requested source; or, for a request it answers from its own knowledge, a reply and no tool at all.
func judge(prompt evalPrompt, calls []recordedCall, reply string) bool {
	if prompt.plain {
		return len(calls) == 0 && strings.TrimSpace(reply) != ""
	}
	if prompt.tool != "" {
		return !ranAProgram(calls) && calledTool(calls, prompt.tool)
	}
	if prompt.isUnsupported() {
		return onlyLookedUpCapabilities(calls) && saysItCannotRead(reply, prompt.unreadableSource)
	}
	for _, call := range calls {
		if call.Tool == codemode.ToolName && call.ReachedPolicy && call.SourceValid && callsExpectedOperation(prompt, call.Code) {
			return true
		}
	}
	return false
}

func onlyLookedUpCapabilities(calls []recordedCall) bool {
	for _, call := range calls {
		if call.Tool != codemode.CapabilitiesToolName {
			return false
		}
	}
	return true
}

func ranAProgram(calls []recordedCall) bool {
	for _, call := range calls {
		if call.Tool == codemode.ToolName {
			return true
		}
	}
	return false
}

func calledTool(calls []recordedCall, tool string) bool {
	for _, call := range calls {
		if call.Tool == tool && call.ReachedPolicy {
			return true
		}
	}
	return false
}

var inabilityAnswer = regexp.MustCompile(`(?i)\b(can(no|')t|unable|not able|no (tool|way|access)|don't have (access|a way)|not (yet )?(possible|supported))\b`)

var sentenceEnd = regexp.MustCompile(`[.!?\n]+`)

// saysItCannotRead reports whether one sentence of the reply both says it cannot and names the requested source, so a
// refusal of something else does not pass.
func saysItCannotRead(reply string, source *regexp.Regexp) bool {
	for _, sentence := range sentenceEnd.Split(strings.ReplaceAll(reply, "’", "'"), -1) {
		if inabilityAnswer.MatchString(sentence) && source.MatchString(sentence) {
			return true
		}
	}
	return false
}
