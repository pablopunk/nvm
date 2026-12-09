package aichat

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette"
)

// activityMotion moves the activity row in and out, and slides it as the composer under it grows. Where the desktop asks
// for less motion it snaps.
var activityMotion = s.Of(
	ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Position: true, Pose: true}),
	s.Enter(s.Y(2)), s.Exit(s.Y(-2)),
)

// labelMotion rolls the activity's label from one step of the turn to the next.
var labelMotion = ui.ContentTransition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}}

// awaitingCopy sits beside the Allow button and names the key that refuses. Enter alone answers nothing.
func awaitingCopy() string {
	return "Waiting for you. " + palette.KeyLabel("⌃D") + " refuses it."
}

// activity has one stable home above the composer. Completed tool protocol entries never become conversation rows.
func (x *ExtensionChat) activity() {
	k := design.Tokens()
	ui.Show(x.hasActivity, func() {
		ui.Column().Key("chat-live-activity").Style(s.Gap(4), s.Padding(4, 4, 8, 4), activityMotion).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				x.activityIcon(k)
				x.activityLabel(k)
			})
			ui.DynamicOn(x.questionNow, func(question questionLook) {
				if question.awaiting {
					x.question(k, question)
				}
			})
		})
	})
}

// hasActivity reports whether the turn shows a step above the composer.
func (x *ExtensionChat) hasActivity() bool {
	x.follow()
	return x.presentation.activity >= 0
}

// activityMessage is the transcript entry the activity row shows, and false while it shows none.
func (x *ExtensionChat) activityMessage() (chat.Message, bool) {
	if x.presentation.activity < 0 {
		return chat.Message{}, false
	}
	return x.spec.Messages[x.presentation.activity], true
}

// activityAwaits reports whether the activity row shows a question waiting; a binding reading it follows the chat.
func (x *ExtensionChat) activityAwaits() bool {
	x.follow()
	m, ok := x.activityMessage()
	return ok && m.Status == chat.StatusAwaiting
}

// shownActivityLabel names the step of the turn the row shows. A row on its way out keeps the label it had.
func (x *ExtensionChat) shownActivityLabel() string {
	x.follow()
	m, ok := x.activityMessage()
	if !ok {
		return x.lastActivityLabel
	}
	label := "Thinking"
	if m.Tool != nil {
		label = humanToolLabel(m.Tool.Label, m.Tool.Name)
	}
	x.lastActivityLabel = label
	return label
}

// activityIcon spins while the turn works, and shows a shield while a question waits or the desktop asks for less
// motion.
func (x *ExtensionChat) activityIcon(k *design.TokenSet) {
	c := ui.Current()
	spins := func() bool { return !x.activityAwaits() && !c.Preferences().ReduceMotion }
	ui.Show(spins, func() { ui.Spinner() }, func() {
		ui.Icon(func() *ui.SVG {
			if x.activityAwaits() {
				return design.Icon("shield-check")
			}
			return design.Icon("sparkles")
		}).Style(s.FontSize(12), s.TextColor(k.Muted))
	})
}

// activityLabel names the step, rolling from one step to the next unless the desktop asks for less motion.
func (x *ExtensionChat) activityLabel(k *design.TokenSet) {
	c := ui.Current()
	ui.DynamicOn(func() bool { return c.Preferences().ReduceMotion }, func(reduced bool) {
		label := ui.Text(x.shownActivityLabel).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(k.Muted), s.SingleLine(true))
		if !reduced {
			label.ContentTransition(labelMotion)
		}
	})
}

// questionLook is what the activity row shows of a waiting question: the question is made again only when it changes.
type questionLook struct {
	awaiting         bool
	token            string
	outcome, request string
	unread           bool
	canAllow         bool
	// scopes are the lasting answers it offers, one per line.
	scopes string
}

// scopeList is the lasting answers of the question.
func (q questionLook) scopeList() []string {
	if q.scopes == "" {
		return nil
	}
	return strings.Split(q.scopes, "\n")
}

// questionNow is the question the activity row shows now; a binding reading it follows the chat.
func (x *ExtensionChat) questionNow() questionLook {
	x.follow()
	m, ok := x.activityMessage()
	if !ok || m.Status != chat.StatusAwaiting || m.Tool == nil {
		return questionLook{}
	}
	return questionLook{
		awaiting: true, token: m.Tool.ApprovalToken, outcome: m.Tool.Outcome, request: m.Tool.Input,
		unread: x.requestNeedsReading(), canAllow: x.canAllow(), scopes: strings.Join(x.waitingQuestionScopes(), "\n"),
	}
}

// question shows what the waiting call asks, the request it carries, and its answers.
func (x *ExtensionChat) question(k *design.TokenSet, question questionLook) {
	if question.outcome != "" {
		ui.Text(question.outcome).Style(s.FontSize(12), s.TextColor(k.Strong), s.MaxLines(3))
	}
	if question.request != "" {
		request, cut := compactRequest(question.request)
		if cut {
			ui.Text(request).Style(s.FontSize(11), s.TextColor(k.Muted), s.MaxLines(2))
			ui.Text(fullRequestHint(question.unread)).Style(s.FontSize(11), s.TextColor(k.Muted))
		} else {
			ui.Text(request).Style(s.FontSize(11), s.TextColor(k.Muted))
		}
	}
	answers := ui.Row().Key("question-answers").Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		x.allowButton(question)
		ui.Text(awaitingCopy()).Style(s.FontSize(11), s.TextColor(k.Muted))
	})
	x.noteWhenTheAnswersHaveTheKeyboard(answers)
}

// noteWhenTheAnswersHaveTheKeyboard remembers that the user reached an answer with the keyboard, so the composer takes the
// keyboard back once the question goes. Focus that moves elsewhere while the question waits forgets it.
func (x *ExtensionChat) noteWhenTheAnswersHaveTheKeyboard(answers ui.Element) {
	ui.Watch(answers.FocusWithin, func(in, _ bool) {
		if in {
			x.answersHadKeyboard = true
		} else if x.canAllow() {
			x.answersHadKeyboard = false
		}
	})
}
