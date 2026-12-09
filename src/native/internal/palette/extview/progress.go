package extview

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// stepAliases maps the status words extensions send to the three states a step shows, as the Electron view does.
var stepAliases = map[string]api.ProgressStatus{
	"done": api.StepComplete, "complete": api.StepComplete, "completed": api.StepComplete, "success": api.StepComplete,
	"active": api.StepActive, "running": api.StepActive, "loading": api.StepActive, "in progress": api.StepActive, "progress": api.StepActive,
	"error": api.StepFailed, "failed": api.StepFailed, "failure": api.StepFailed,
}

// normalizeStep is the state a step shows. Unknown or missing statuses are pending.
func normalizeStep(status api.ProgressStatus) api.ProgressStatus {
	if state, ok := stepAliases[string(status)]; ok {
		return state
	}
	if status == api.StepComplete || status == api.StepActive || status == api.StepFailed {
		return status
	}
	return api.StepPending
}

// progressPage shows a step or determinate progress view. Its body is read-only.
func (s *Session) progressPage() *palette.View {
	return &palette.View{
		Title: s.view.Title, HideInput: true,
		Body: func(_ search.Host) { drawProgress(s.view.Progress) },
	}
}

func drawProgress(spec *api.ProgressSpec) {
	if spec == nil {
		return
	}
	t := design.Tokens()
	ui.Column().Style(style.Gap(6), style.Padding(14)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(progressSummary(spec)).Style(style.FontSize(13), style.TextColor(t.Strong))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if line := progressAmount(spec); line != "" {
			// TODO(mygo 1.0): .TextColor(t.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(11), style.TextColor(t.Tertiary))
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, step := range spec.Steps {
			state := normalizeStep(step.Status)
			ui.Row().Style(style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(stepColor(t, state)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(stepMarker(state)).Style(style.FontSize(11), style.TextColor(stepColor(t, state)))
				// TODO(mygo 1.0): .TextColor(t.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(step.Title).Style(style.FontSize(11), style.TextColor(t.Primary))
			})
		}
	})
}

// progressSummary is the label, else the status, else "Working…", as the Electron view shows it.
func progressSummary(spec *api.ProgressSpec) string {
	return orDefault(spec.Label, orDefault(spec.Status, "Working…"))
}

// progressAmount names how far along the work is: the explicit value of a determinate bar, else the count of done steps.
func progressAmount(spec *api.ProgressSpec) string {
	total, value := spec.Total, spec.Value
	if total <= 0 {
		total = len(spec.Steps)
		value = 0
		for _, step := range spec.Steps {
			if normalizeStep(step.Status) == api.StepComplete {
				value++
			}
		}
	}
	if total <= 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d · %d%%", value, total, value*100/total)
}

func stepMarker(state api.ProgressStatus) string {
	switch state {
	case api.StepComplete:
		return "✓"
	case api.StepActive:
		return "●"
	case api.StepFailed:
		return "✕"
	}
	return "○"
}

func stepColor(t *design.TokenSet, state api.ProgressStatus) style.Color {
	switch state {
	case api.StepComplete:
		return t.Strong
	case api.StepActive:
		return t.AccentEmphasis
	case api.StepFailed:
		return t.Danger
	}
	return t.Tertiary
}
