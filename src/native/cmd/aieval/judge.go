package main

import (
	"regexp"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
)

func wantOf(prompt evalPrompt) string {
	if prompt.accessor == cannotYet {
		return "say it cannot do that, run no program"
	}
	return "a source-valid program calling ctx." + prompt.accessor + "()." + strings.Join(prompt.methods, " or .")
}

// judge says whether a reply did what the prompt wants: a source-valid program on the expected accessor that calls one
// of the expected methods, or, for a request Nevermind cannot serve, no program and a reply that says so.
func judge(prompt evalPrompt, calls []recordedCall, reply string) bool {
	if prompt.accessor == cannotYet {
		return !ranAProgram(calls) && saysItCannot(reply)
	}
	for _, call := range calls {
		if call.Tool == codemode.ToolName && call.SourceValid && callsExpectedOperation(prompt, call.Code) {
			return true
		}
	}
	return false
}

func ranAProgram(calls []recordedCall) bool {
	for _, call := range calls {
		if call.Tool == codemode.ToolName {
			return true
		}
	}
	return false
}

func callsExpectedOperation(prompt evalPrompt, code string) bool {
	if !strings.Contains(code, "ctx."+prompt.accessor+"()") {
		return false
	}
	for _, method := range prompt.methods {
		if strings.Contains(code, "."+method+"(") {
			return true
		}
	}
	return false
}

var inabilityAnswer = regexp.MustCompile(`(?i)\b(can(no|')t|unable|not able|no (tool|way|access)|don't have (access|a way)|not (yet )?(possible|supported))\b`)

// saysItCannot reports whether the reply plainly says the request cannot be served.
func saysItCannot(reply string) bool {
	return inabilityAnswer.MatchString(strings.ReplaceAll(reply, "’", "'"))
}
