package scriptcommands

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// Timeouts of a script run: a script that shows its output when it ends may take longer than one that only reports.
const (
	quickTimeoutMs = 30_000
	fullTimeoutMs  = 120_000
)

// maxToastRunes keeps a compact message short enough to read in a toast.
const maxToastRunes = 160

// ansiSequence matches the colour and cursor codes a script prints.
var ansiSequence = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// Output is what a finished script printed.
type Output struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// execute runs a script with its arguments through the shell service, in its own folder unless the header names one.
func execute(ctx api.Context, script Script, args []string) (Output, error) {
	timeout := int64(quickTimeoutMs)
	if script.Header.Mode == ModeFullOutput {
		timeout = fullTimeoutMs
	}
	dir := script.Header.Directory
	if dir == "" {
		dir = filepath.Dir(script.Path)
	}
	result, err := ctx.Desktop().Shell().Exec(script.Path, args, api.ShellOptions{CWD: dir, TimeoutMs: timeout})
	if err != nil {
		return Output{}, err
	}
	return Output{Stdout: clean(result.Stdout), Stderr: clean(result.Stderr), ExitCode: result.ExitCode}, nil
}

// clean strips terminal codes and trailing blank space from printed text.
func clean(text string) string {
	return strings.TrimSpace(ansiSequence.ReplaceAllString(text, ""))
}

// lastLine is the last non-empty line of text.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

// truncate shortens text to n runes with an ellipsis.
func truncate(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[:n-1]) + "…"
}

// argumentValues are the arguments the run was given, in the order the header declares them. Values come from the
// palette's prompt, or from the command line's argument1 to argument3.
func argumentValues(script Script, in api.Invocation) []string {
	values := make([]string, len(script.Header.Arguments))
	for i := range values {
		name := argumentName(i)
		if value, ok := in.Launch.Arguments[name]; ok {
			values[i] = value
		} else {
			values[i] = in.Form[name].Text
		}
	}
	return values
}

// argumentName is the field and command line name of the argument at index: argument1 to argument3.
func argumentName(index int) string {
	return "argument" + strconv.Itoa(index+1)
}

// needsPrompt reports whether the run must first ask for the script's arguments.
func needsPrompt(script Script, in api.Invocation) bool {
	return len(script.Header.Arguments) > 0 && len(in.Form) == 0 && len(in.Launch.Arguments) == 0
}

// resultFor turns a finished run into what the script's mode shows: a preview of the output, a toast with its last line,
// nothing, or the line stored for the inline subtitle. A script that exits with an error always says so.
func resultFor(ctx api.Context, script Script, out Output) api.Result {
	title := script.Header.Title
	if out.ExitCode != 0 {
		return api.Result{Toast: &api.Toast{Message: truncate(failureMessage(title, out), maxToastRunes), Tone: string(api.ToneDanger)}, View: failureView(script, out)}
	}
	switch script.Header.Mode {
	case ModeFullOutput:
		view := outputView(title, out.Stdout)
		return api.Result{View: &view}
	case ModeCompact:
		if line := lastLine(out.Stdout); line != "" {
			return api.Result{Toast: &api.Toast{Message: truncate(line, maxToastRunes), Tone: string(api.ToneSuccess)}}
		}
		return api.Result{Toast: &api.Toast{Message: title + " finished", Tone: string(api.ToneSuccess)}}
	case ModeInline:
		_ = ctx.Storage().Set(inlineKey(script.ID), lastLine(out.Stdout))
		ctx.Views().InvalidateRoot()
	}
	return api.Result{}
}

// failureView shows what a failed full-output script printed, so its error can be read; other modes show a toast only.
func failureView(script Script, out Output) *api.View {
	if script.Header.Mode != ModeFullOutput {
		return nil
	}
	view := outputView(script.Header.Title, strings.TrimSpace(out.Stdout+"\n"+out.Stderr))
	return &view
}

// failureMessage names a failed run by its last error line, or its exit code.
func failureMessage(title string, out Output) string {
	if line := lastLine(out.Stderr); line != "" {
		return title + " failed: " + line
	}
	return fmt.Sprintf("%s exited with code %d", title, out.ExitCode)
}

// outputView is a read-only preview of a script's output in a code block, with an action that copies it.
func outputView(title, text string) api.View {
	if text == "" {
		text = "(no output)"
	}
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	view := api.PreviewView(title, fence+"\n"+text+"\n"+fence)
	view.Actions = []api.Action{api.CopyText("Copy Output", text, false)}
	return view
}

// inlineKey is the storage key of the line an inline script last printed.
func inlineKey(id string) string {
	return "inline:" + id
}

// failureToast is the toast of a script that could not run at all, such as one that is not executable.
func failureToast(script Script, err error) api.Result {
	message := script.Header.Title + " could not run: " + err.Error()
	if strings.Contains(strings.ToLower(err.Error()), "permission denied") {
		message = script.Header.Title + " is not executable. Run chmod +x on " + filepath.Base(script.Path)
	}
	return api.Result{Toast: &api.Toast{Message: truncate(message, maxToastRunes), Tone: string(api.ToneDanger)}}
}
