package scriptcommands

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Mode says what a script's output becomes. The names are Raycast's.
type Mode string

// The output modes of a script command.
const (
	ModeFullOutput Mode = "fullOutput"
	ModeCompact    Mode = "compact"
	ModeSilent     Mode = "silent"
	ModeInline     Mode = "inline"
)

// ArgumentKind is the type of one script argument: free text, text that is hidden as typed, or a choice.
type ArgumentKind string

// The argument types a header may declare.
const (
	ArgText     ArgumentKind = "text"
	ArgPassword ArgumentKind = "password"
	ArgDropdown ArgumentKind = "dropdown"
)

// Choice is one option of a dropdown argument.
type Choice struct {
	Title string `json:"title"`
	Value string `json:"value"`
}

// Argument is one positional input a script declares with @raycast.argument1 to argument3.
type Argument struct {
	Kind        ArgumentKind
	Placeholder string
	Optional    bool
	Choices     []Choice
}

// Header is what a script's metadata comments declare.
type Header struct {
	Title       string
	Mode        Mode
	Icon        string
	PackageName string
	Description string
	Directory   string
	Arguments   []Argument
	// Refresh is how often an inline script runs again. Zero means it runs only on demand.
	Refresh time.Duration
}

// MaxArguments is how many arguments a script may declare, as Raycast allows.
const MaxArguments = 3

// minRefresh is the shortest refresh time of an inline script, as Raycast allows.
const minRefresh = 10 * time.Second

// headerLines is how far into a file the metadata may start; it is declared in the first comment lines.
const headerLines = 60

// metadataLine matches a comment line that carries one key: "# @raycast.title Name", "// @nevermind.mode compact".
var metadataLine = regexp.MustCompile(`^\s*(?:#+|//+|--+|;+|%+)\s*@(raycast|nevermind)\.([A-Za-z0-9]+)\s*(.*?)\s*$`)

// ParseHeader reads the metadata comments of a script. The Raycast keys and their @nevermind aliases are one
// vocabulary; an alias wins when both name a key. A file without a title and a valid mode is not a script command.
func ParseHeader(source string) (Header, error) {
	values := map[string]string{}
	fromAlias := map[string]bool{}
	for i, line := range strings.Split(source, "\n") {
		if i >= headerLines {
			break
		}
		match := metadataLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if match == nil {
			continue
		}
		key, alias := strings.ToLower(match[2]), match[1] == "nevermind"
		if _, seen := values[key]; seen && fromAlias[key] && !alias {
			continue
		}
		values[key], fromAlias[key] = match[3], alias
	}
	return headerOf(values)
}

// headerOf builds a Header from the collected keys.
func headerOf(values map[string]string) (Header, error) {
	header := Header{Title: values["title"], Icon: values["icon"], PackageName: values["packagename"], Description: values["description"], Directory: values["currentdirectorypath"]}
	if header.Title == "" {
		return Header{}, fmt.Errorf("no title")
	}
	header.Mode = Mode(values["mode"])
	switch header.Mode {
	case ModeFullOutput, ModeCompact, ModeSilent, ModeInline:
	default:
		return Header{}, fmt.Errorf("mode %q is not fullOutput, compact, silent or inline", values["mode"])
	}
	for n := 1; n <= MaxArguments; n++ {
		raw, ok := values["argument"+strconv.Itoa(n)]
		if !ok {
			continue
		}
		argument, err := parseArgument(raw)
		if err != nil {
			return Header{}, fmt.Errorf("argument%d: %w", n, err)
		}
		header.Arguments = append(header.Arguments, argument)
	}
	return header, finishInline(&header, values["refreshtime"])
}

// finishInline reads the refresh time and refuses an inline script that takes arguments, which it could never be
// given when it runs by itself.
func finishInline(header *Header, refresh string) error {
	if refresh != "" {
		every, err := ParseRefresh(refresh)
		if err != nil {
			return err
		}
		header.Refresh = every
	}
	if header.Mode == ModeInline && len(header.Arguments) > 0 {
		return fmt.Errorf("an inline script cannot take arguments")
	}
	return nil
}

// argumentJSON is the JSON object of an argument declaration.
type argumentJSON struct {
	Type           string   `json:"type"`
	Placeholder    string   `json:"placeholder"`
	Optional       bool     `json:"optional"`
	Secure         bool     `json:"secure"`
	Data           []Choice `json:"data"`
	PercentEncoded bool     `json:"percentEncoded"`
}

// parseArgument reads one argument declaration, a JSON object.
func parseArgument(raw string) (Argument, error) {
	var declared argumentJSON
	if err := json.Unmarshal([]byte(raw), &declared); err != nil {
		return Argument{}, fmt.Errorf("not a JSON object: %v", err)
	}
	argument := Argument{Placeholder: declared.Placeholder, Optional: declared.Optional}
	switch ArgumentKind(declared.Type) {
	case ArgText, "":
		argument.Kind = ArgText
		if declared.Secure {
			argument.Kind = ArgPassword
		}
	case ArgPassword:
		argument.Kind = ArgPassword
	case ArgDropdown:
		if len(declared.Data) == 0 {
			return Argument{}, fmt.Errorf("a dropdown needs data")
		}
		argument.Kind, argument.Choices = ArgDropdown, declared.Data
	default:
		return Argument{}, fmt.Errorf("type %q is not text, password or dropdown", declared.Type)
	}
	return argument, nil
}

// ParseRefresh reads a refresh time such as "10s", "5m", "1h" or "1d", raised to the 10 second minimum.
func ParseRefresh(text string) (time.Duration, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("empty refresh time")
	}
	unit := map[byte]time.Duration{'s': time.Second, 'm': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}[text[len(text)-1]]
	count, err := strconv.Atoi(text[:len(text)-1])
	if unit == 0 || err != nil || count <= 0 {
		return 0, fmt.Errorf("refresh time %q is not a count and one of s, m, h or d", text)
	}
	return max(time.Duration(count)*unit, minRefresh), nil
}
