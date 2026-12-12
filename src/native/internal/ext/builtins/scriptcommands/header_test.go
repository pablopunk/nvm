package scriptcommands

import (
	"strings"
	"testing"
	"time"
)

const fullHeader = `#!/bin/bash

# Required parameters:
# @raycast.schemaVersion 1
# @raycast.title Search Notes
# @raycast.mode fullOutput

# Optional parameters:
# @raycast.icon search
# @raycast.packageName Notes Tools
# @raycast.description Finds notes
# @raycast.argument1 { "type": "text", "placeholder": "Query" }
# @raycast.argument2 { "type": "dropdown", "placeholder": "Folder", "optional": true, "data": [{"title": "Work", "value": "work"}, {"title": "Home", "value": "home"}] }
# @raycast.argument3 { "type": "text", "secure": true, "placeholder": "Token", "optional": true }

echo hi
`

func TestParseHeaderReadsEveryRaycastKey(t *testing.T) {
	header, err := ParseHeader(fullHeader)
	if err != nil {
		t.Fatal(err)
	}
	if header.Title != "Search Notes" || header.Mode != ModeFullOutput || header.Icon != "search" || header.PackageName != "Notes Tools" || header.Description != "Finds notes" {
		t.Fatalf("header = %+v", header)
	}
	if len(header.Arguments) != 3 {
		t.Fatalf("arguments = %+v, want three", header.Arguments)
	}
	query, folder, token := header.Arguments[0], header.Arguments[1], header.Arguments[2]
	if query.Kind != ArgText || query.Optional || query.Placeholder != "Query" {
		t.Fatalf("argument1 = %+v", query)
	}
	if folder.Kind != ArgDropdown || !folder.Optional || len(folder.Choices) != 2 || folder.Choices[1].Value != "home" {
		t.Fatalf("argument2 = %+v", folder)
	}
	if token.Kind != ArgPassword {
		t.Fatalf("argument3 = %+v, want a secure text to be a password", token)
	}
}

func TestParseHeaderAcceptsNevermindAliasesAndOtherCommentStyles(t *testing.T) {
	header, err := ParseHeader("// @nevermind.title Hello\n-- @nevermind.mode silent\n; @nevermind.packageName Pkg\n")
	if err != nil || header.Title != "Hello" || header.Mode != ModeSilent || header.PackageName != "Pkg" {
		t.Fatalf("header = %+v, err %v", header, err)
	}
}

func TestParseHeaderPrefersTheAliasOverRaycast(t *testing.T) {
	for _, source := range []string{
		"# @raycast.title Old\n# @nevermind.title New\n# @raycast.mode compact\n",
		"# @nevermind.title New\n# @raycast.title Old\n# @raycast.mode compact\n",
	} {
		header, err := ParseHeader(source)
		if err != nil || header.Title != "New" {
			t.Fatalf("header = %+v, err %v; want the alias to win", header, err)
		}
	}
}

func TestParseHeaderRefusesWhatIsNotAScriptCommand(t *testing.T) {
	cases := map[string]string{
		"no metadata":        "#!/bin/sh\necho hi\n",
		"no title":           "# @raycast.mode compact\n",
		"no mode":            "# @raycast.title X\n",
		"unknown mode":       "# @raycast.title X\n# @raycast.mode loud\n",
		"bad argument":       "# @raycast.title X\n# @raycast.mode compact\n# @raycast.argument1 nope\n",
		"unknown arg type":   "# @raycast.title X\n# @raycast.mode compact\n# @raycast.argument1 {\"type\":\"date\"}\n",
		"empty dropdown":     "# @raycast.title X\n# @raycast.mode compact\n# @raycast.argument1 {\"type\":\"dropdown\"}\n",
		"inline with args":   "# @raycast.title X\n# @raycast.mode inline\n# @raycast.argument1 {\"type\":\"text\"}\n",
		"bad refresh":        "# @raycast.title X\n# @raycast.mode inline\n# @raycast.refreshTime soon\n",
		"metadata far below": strings.Repeat("\n", headerLines) + "# @raycast.title X\n# @raycast.mode compact\n",
	}
	for name, source := range cases {
		if header, err := ParseHeader(source); err == nil {
			t.Errorf("%s: parsed %+v, want an error", name, header)
		}
	}
}

func TestParseRefreshAcceptsUnitsAndRaisesToTheMinimum(t *testing.T) {
	for text, want := range map[string]time.Duration{"10s": 10 * time.Second, "2s": 10 * time.Second, "5m": 5 * time.Minute, "1h": time.Hour, "1d": 24 * time.Hour} {
		if got, err := ParseRefresh(text); err != nil || got != want {
			t.Errorf("ParseRefresh(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "m", "0s", "-5m", "5w", "abc"} {
		if _, err := ParseRefresh(text); err == nil {
			t.Errorf("ParseRefresh(%q) succeeded", text)
		}
	}
}

func TestInlineHeaderCarriesItsRefreshTime(t *testing.T) {
	header, err := ParseHeader("# @raycast.title Clock\n# @raycast.mode inline\n# @raycast.refreshTime 1m\n")
	if err != nil || header.Refresh != time.Minute {
		t.Fatalf("header = %+v, err %v", header, err)
	}
}
