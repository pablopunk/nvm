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

// activityMotion moves the status in and out within its line. Where the desktop asks for less motion it snaps.
var activityMotion = s.Of(
	ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Position: true, Pose: true}),
	s.Enter(s.Y(2)), s.Exit(s.Y(-2)),
)

// awaitingCopy sits beside the Allow button and names the key that refuses. Enter alone answers nothing.
func awaitingCopy() string {
	return "Waiting for you. " + palette.KeyLabel("⌃D") + " refuses it."
}

// activity has one stable home above the composer: a status line of fixed height, then the question a step waits on.
// The line keeps its room while no turn runs, so a turn that starts, moves between steps or ends never moves the
// transcript. Completed tool steps and reasoning never become conversation rows.
func (x *ExtensionChat) activity() {
	k := design.Tokens()
	ui.Column().Key("chat-live-activity").Style(s.Gap(4), s.Padding(4, 4, 8, 4)).Children(func() {
		ui.Row().Style(s.Height(statusLineHeight), s.Align(s.Center)).Children(func() {
			ui.Show(x.hasActivity, func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.MinWidth(0), activityMotion).Children(func() {
					c := ui.Current()
					ui.DynamicOn(func() statusMotion { return x.statusMotionOf(c) }, func(m statusMotion) { x.statusLine(k, m) })
				})
			})
		})
		ui.DynamicOn(x.questionNow, func(question questionLook) {
			if question.awaiting {
				ui.Column().Style(s.Gap(design.InnerInset), s.Padding(design.Inset, design.ControlPad), s.Radius(design.InnerRadius), s.Background(k.AccentSoft), s.BorderWidth(1), s.BorderColor(k.AccentMuted)).Children(func() {
					x.question(k, question)
				})
			}
		})
	})
}

// statusLine is the Nevermind bolt breathing beside the step's name, which a band of light crosses now and then and
// which morphs into the next step's, what the step works on, and how long the turn has run. While a question waits,
// nothing moves: the turn waits for the user.
func (x *ExtensionChat) statusLine(k *design.TokenSet, m statusMotion) {
	var label, detail ui.Element
	if m.awaiting {
		ui.Icon(design.BrandBolt(statusMarkSize)).Style(s.FontSize(statusMarkSize), s.TextColor(k.Accent))
		label = ui.Text(x.shownActivityLabel).Style(statusLabelStyle(), s.TextColor(k.Muted))
	} else {
		design.BreathingBolt(statusMarkSize, k.Accent)
		label = design.ShimmerText(x.shownActivityLabel, k.Muted, k.Strong).Style(statusLabelStyle())
	}
	detail = ui.Text(x.shownActivityDetail).Style(s.FontSize(12), s.TextColor(k.Tertiary), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
	if !m.reduced {
		label.ContentTransition(stepMorph)
		detail.Style(detailGlide).ContentTransition(ui.ContentTransition{Animation: detailChange})
	}
	ui.Box().Style(s.Grow(1))
	if !m.awaiting {
		x.elapsed(k)
	}
}

// statusMotion is what decides how the status line moves: a question waiting holds it still, as the desktop asking
// for less motion does its transitions.
type statusMotion struct{ awaiting, reduced bool }

// statusMotionOf is how the status line moves now in c; a binding reading it follows the chat and the desktop.
func (x *ExtensionChat) statusMotionOf(c *ui.Context) statusMotion {
	return statusMotion{awaiting: x.activityAwaits(), reduced: c.Preferences().ReduceMotion}
}

// statusMarkSize is the size of the bolt that leads the status line.
const statusMarkSize = 12

// statusLabelStyle is the look of the step's name.
func statusLabelStyle() s.Attr {
	return s.Of(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
}

// stepMorph morphs one step's name into the next: the letters both share slide to their new places, the others fade,
// as Magic Move does by characters. Where the desktop asks for less motion it fades.
var stepMorph = ui.ContentTransition{Morph: true, Animation: stepChange}

// stepChange is how long one step takes to become the next.
var stepChange = ui.Animation{Duration: 420 * time.Millisecond, Ease: ui.EaseInOut}

// detailChange brings the next step's detail in once its name has mostly morphed, so the two never overlap.
var detailChange = ui.Animation{Duration: 220 * time.Millisecond, Delay: 300 * time.Millisecond, Ease: ui.EaseOut}

// detailGlide slides the detail along as the step's name before it morphs to another width.
var detailGlide = ui.Animate(&ui.Transition{Animation: stepChange, Position: true})

// elapsed shows how long the turn has run, once it runs a while, counting each second.
func (x *ExtensionChat) elapsed(k *design.TokenSet) {
	tick := ui.Loop(time.Second, ui.Linear)
	ui.Text(func() string {
		tick.Get()
		status := x.shownStatus()
		return elapsedLabel(status.since, x.now())
	}).Style(s.FontSize(12), s.TextColor(k.Tertiary), s.SingleLine(true))
}

// now is the chat's clock, or the zero time when it has none.
func (x *ExtensionChat) now() time.Time {
	if x.page.deps.Now == nil {
		return time.Time{}
	}
	return x.page.deps.Now()
}

// hasActivity reports whether a turn runs, which the status line then shows; a binding reading it follows the chat.
func (x *ExtensionChat) hasActivity() bool {
	_, live := x.liveStatusNow()
	return live
}

// activityAwaits reports whether the status line waits on a question; a binding reading it follows the chat.
func (x *ExtensionChat) activityAwaits() bool { return x.shownStatus().awaiting }

// liveStatusNow is the status of the running turn, and false while none runs; a binding reading it follows the chat.
func (x *ExtensionChat) liveStatusNow() (liveStatus, bool) {
	x.follow()
	return statusOf(x.spec.Messages, x.presentation, x.spec.Answering)
}

// shownStatus is the status the line shows. A line on its way out keeps the status it had.
func (x *ExtensionChat) shownStatus() liveStatus {
	status, live := x.liveStatusNow()
	if !live {
		return x.lastStatus
	}
	x.lastStatus = status
	return status
}

// activityMessage is the transcript entry the activity row shows, and false while it shows none.
func (x *ExtensionChat) activityMessage() (chat.Message, bool) {
	if x.presentation.activity < 0 {
		return chat.Message{}, false
	}
	return x.spec.Messages[x.presentation.activity], true
}

// shownActivityLabel names the step of the turn the line shows.
func (x *ExtensionChat) shownActivityLabel() string { return x.shownStatus().label }

// shownActivityDetail is what the step works on: the tool's request, or the newest line of the model's reasoning.
func (x *ExtensionChat) shownActivityDetail() string { return x.shownStatus().detail }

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
		ui.Text(question.outcome).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(k.Strong), s.MaxLines(3))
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
