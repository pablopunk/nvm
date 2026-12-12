package aichat

import (
	"reflect"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/diag/analytics"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// ExtensionChatSpec is what an extension's chat view shows. Messages are the transcript; Send receives the typed text
// and the pictures attached to it on the UI thread; Allow, which only the host sets, allows the waiting question the
// transcript shows, by the host-issued token its row carries; QuestionWaits, set with Allow, reports whether the chat store
// still waits on the question of a token, the truth a stale transcript may lag behind; Stop is nil when the view offers no stop; ChooseTier is nil when the view has no tier
// picker. Attach lets the composer take pictures and AttachFiles files of any kind, through PickFiles and PasteImages. Side returns the page drawn beside the
// transcript, or nil for none. Actions are the view's action panel rows. Placeholder is the composer's prompt, and Draft the text it starts with.
type ExtensionChatSpec struct {
	Title       string
	Messages    []chat.Message
	Placeholder string
	Draft       string
	// DraftAttachments are what the composer starts with, as Draft is the text it starts with.
	DraftAttachments chat.Attachments
	// Answering marks a turn that still runs where the transcript shows nothing running, such as while a call prepares.
	Answering   bool
	Tier        chat.Tier
	Attach      bool
	AttachFiles bool
	// PickFiles opens the chooser for what a message attaches, any file, and hands what was read to done on the UI
	// thread: pictures as pictures when pictures is set, every other file by its path.
	PickFiles func(pictures bool, done func(chat.Attachments))
	// PasteImages reads the picture on the clipboard when a paste carries no text: nil when there is none, with the copy
	// of the problem when one could not be taken. Nil leaves pastes to the text alone.
	PasteImages func() ([]chat.Image, string)
	// Send hands a message to the owner, which calls failed when the message could not be sent.
	Send  func(h search.Host, text string, attached chat.Attachments, failed func())
	Allow func(h search.Host, token string)
	// AllowLasting allows the question of token with a lasting answer its row offers, such as "always".
	AllowLasting func(h search.Host, token, scope string)
	// KeyboardAllow offers Allow on its own shortcut too. Without it Allow is a click, and its button shows no key.
	KeyboardAllow bool
	QuestionWaits func(token string) bool
	Stop          func(h search.Host)
	ChooseTier    func(h search.Host, tier chat.Tier)
	Actions       func() []search.Action
	CopyMessage   func(h search.Host, index int)
	CopyRevision  *byte
	Side          func() *palette.View
	// Host receives the palette host when the page shows and after each change of the palette, so the owner can start
	// work that needs it.
	Host func(h search.Host)
}

// ExtensionChat draws an extension's chat view with the host's transcript, reasoning and tool rows, and composer. It
// keeps what the user opened, typed and attached while the page lives; the owner hands it each new spec with SetSpec,
// or names where to read it with SpecFrom.
type ExtensionChat struct {
	spec         ExtensionChatSpec
	presentation chatPresentation
	page         *page
	// rev counts the changes of what the chat shows: its spec, the request read whole, the side shown. Bindings read it.
	rev           *ui.Signal[uint64]
	draft         *ui.Signal[string]
	draftSeeded   bool
	attached      *ui.Signal[chat.Attachments]
	input         ui.Element
	composerArea  *ui.TextAreaElement
	host          search.Host
	side          *palette.Side
	sideRoot      *palette.View
	previewHidden bool
	specFrom      func() ExtensionChatSpec
	copyRevision  *byte
	copyActions   []search.Action
	// drawnAllowToken is the question whose Allow the last frame painted, the one ⌘Enter answers; madeAllowToken is the
	// one the activity row shows since, which paintAllow makes the drawn one as the next frame paints.
	drawnAllowToken string
	madeAllowToken  string
	paintAllow      *ui.FrameLoop
	// readRequestToken is the question whose whole request the user opened with Show Full Request.
	readRequestToken string
	// answersHadKeyboard marks that one of the waiting question's answer buttons has the keyboard.
	answersHadKeyboard bool
	// lastActivityLabel is the label the activity row showed last, which it keeps while it leaves.
	lastActivityLabel string
	// footerRun is the footer's primary action as primaryKey last described it, bound to what the footer showed.
	footerRun func()
}

// NewExtensionChat returns the renderer. reply draws a reply's Markdown and now reads the clock for the progress rows.
func NewExtensionChat(reply func(src func() string, streaming bool), now func() time.Time) *ExtensionChat {
	x := &ExtensionChat{
		presentation: presentChat(nil),
		rev:          ui.NewSignal[uint64](0),
		draft:        ui.NewSignal(""),
		attached:     ui.NewSignalFunc(chat.Attachments{}, sameAttachments),
	}
	x.page = newPage(renderDeps{Reply: reply, Now: now}, x.liveMessage)
	return x
}

// sameAttachments reports whether two sets of attachments carry the same pictures and files.
func sameAttachments(a, b chat.Attachments) bool { return reflect.DeepEqual(a, b) }

// SetSpec replaces what the view shows with spec, as the owner does after each render. It runs on the UI thread, where a
// handler or a posted update runs, never while a view is made.
func (x *ExtensionChat) SetSpec(spec ExtensionChatSpec) {
	x.spec = spec
	x.seedDraftOnce(spec.Draft, spec.DraftAttachments)
	x.presentation = presentChat(spec.Messages)
	x.followSideRoot()
	x.touch()
}

// touch tells the bindings that read the chat that it changed.
func (x *ExtensionChat) touch() { x.rev.Set(x.rev.Peek() + 1) }

// follow reads the chat's revision, so the binding, memo or watch calling it follows every change of the chat.
func (x *ExtensionChat) follow() { x.rev.Get() }

// seedDraftOnce puts the view's draft in an untouched composer the first time the view brings one; later specs, such as a
// refreshed transcript, never overwrite what the user typed.
func (x *ExtensionChat) seedDraftOnce(draft string, attachments chat.Attachments) {
	if x.draftSeeded || (draft == "" && attachments.Empty()) {
		return
	}
	x.draftSeeded = true
	if x.draft.Peek() == "" {
		x.draft.Set(draft)
	}
	if x.attached.Peek().Empty() {
		x.attached.Set(attachments)
	}
}

// SpecFrom makes the view read its spec from fn as its page shows and after every change of the palette, so a view the
// owner changed and refreshed, such as a streamed transcript, shows its current state without the owner rebuilding the
// page.
func (x *ExtensionChat) SpecFrom(fn func() ExtensionChatSpec) {
	x.specFrom = fn
}

// View is the palette page that draws the chat: the transcript above the composer, with the view's actions and, when
// the spec has one, the side page beside it.
func (x *ExtensionChat) View() *palette.View {
	return &palette.View{
		Title:                x.spec.Title,
		Category:             analytics.PageViewAIChat,
		Body:                 x.body,
		Input:                &x.input,
		Actions:              x.actions,
		OnKey:                x.allowShortcut,
		ActionsVersion:       x.actionsVersion,
		Primary:              x.primaryKey,
		FooterControl:        x.tierPicker,
		FooterControlVisible: x.hasTierPicker,
		FooterPrimary:        x.footerPrimary,
		Side:                 x.sideFor,
		SurvivesHide:         true,
	}
}

// body draws the transcript and the composer on the pane's own surface. It runs once each time the page comes on top.
func (x *ExtensionChat) body(h search.Host) {
	x.host = h
	k := design.Tokens()
	x.followTheOwner(h)
	x.followThePaintedAllow()
	x.refocusWhenAReplyEnds()
	x.refocusWhenTheAnswersGoAway()
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinHeight(0), s.Padding(design.Inset, design.Inset, 0, design.Inset)).Children(func() {
		x.transcript()
		x.activity()
		x.composer(k)
	})
}

func (x *ExtensionChat) awaitingAnswer() bool {
	return x.presentation.awaiting
}

// streaming reports whether the turn still runs and no question waits, which is when the view offers Stop and sends
// nothing: the newest message is arriving, a tool runs, or the turn answers between a call and its row.
func (x *ExtensionChat) streaming() bool {
	return x.presentation.busy || (x.spec.Answering && !x.presentation.awaiting)
}

// streamingNow is streaming for a binding: it follows the chat.
func (x *ExtensionChat) streamingNow() bool {
	x.follow()
	return x.streaming()
}

func (x *ExtensionChat) hasTierPicker() bool {
	x.follow()
	return x.spec.ChooseTier != nil
}

// footerPrimary runs the footer's primary button: the action primaryKey bound when it described the button, so a click
// on Allow answers the question the footer showed, never one that started to wait since.
func (x *ExtensionChat) footerPrimary() {
	if x.footerRun != nil {
		x.footerRun()
	}
}

// tierPicker names the tier the next reply uses. It is shown only when the view handles tier changes, and a press opens
// the native menu of the tiers. The backend's model and route names are never shown.
func (x *ExtensionChat) tierPicker() {
	ui.DynamicOn(x.shownTier, func(tier chat.Tier) {
		design.Select(design.SelectData{
			Options:    tierTitles(),
			Selected:   slices.Index(tierOrder, tier),
			IsDisabled: x.streamingNow,
			OnChoose:   x.chooseTier,
		})
	})
}

// shownTier is the tier the picker names now.
func (x *ExtensionChat) shownTier() chat.Tier {
	x.follow()
	return x.spec.Tier
}

// chooseTier hands the tier chosen in the picker's menu to the view.
func (x *ExtensionChat) chooseTier(option int) {
	if x.spec.ChooseTier != nil && option >= 0 && option < len(tierOrder) {
		x.spec.ChooseTier(x.host, tierOrder[option])
	}
}

// actions are the view's action rows, the reasoning toggle before the tier row, then the preview toggle and focus rows
// when the view has a side page.
func (x *ExtensionChat) actions() []search.Action {
	x.follow()
	var out []search.Action
	if x.spec.Actions != nil {
		out = append(out, x.spec.Actions()...)
	}
	if request := x.showFullRequestAction(); request != nil {
		out = append(out, *request)
	}
	out = append(out, x.messageCopyActions()...)
	out = withThinkingRow(out, x.thinkingAction())
	if x.spec.Side == nil || x.spec.Side() == nil {
		return out
	}
	out = append(out, x.previewAction())
	if !x.previewHidden {
		out = append(out, x.focusPreviewAction())
	}
	return out
}

// previewAction shows or hides the side page beside the transcript, as ⌃⇧P does on the AI Chats page.
func (x *ExtensionChat) previewAction() search.Action {
	title := "Show Preview"
	if !x.previewHidden {
		title = "Hide Preview"
	}
	return search.Action{Title: title, Label: palette.KeyLabel("⌃⇧P"), Key: ui.KeyP, Mods: palette.Mod | ui.Shift, Dismiss: search.DismissNever,
		Run: func(h search.Host) {
			x.previewHidden = !x.previewHidden
			x.touch()
			h.Refresh()
		}}
}

// focusPreviewAction gives the keyboard to the side page.
func (x *ExtensionChat) focusPreviewAction() search.Action {
	return search.Action{Title: "Focus Preview", Dismiss: search.DismissNever, Run: func(search.Host) {
		x.side.Focus()
	}}
}

// sideFor is the side page beside the transcript, or nil while the user hides it or the view has none. The palette
// page of the side is kept while the chat lives, so its search and cursor survive, and SetSpec hands it the view the
// owner returns.
func (x *ExtensionChat) sideFor() *palette.Side {
	x.follow()
	if x.spec.Side == nil || x.previewHidden {
		return nil
	}
	view := x.spec.Side()
	if view == nil {
		return nil
	}
	if x.side == nil {
		x.side, x.sideRoot = palette.NewSide(view), view
	}
	return x.side
}

// followSideRoot gives the side the page the owner returns now, when it changed.
func (x *ExtensionChat) followSideRoot() {
	if x.side == nil || x.spec.Side == nil {
		return
	}
	if view := x.spec.Side(); view != nil && view != x.sideRoot {
		x.sideRoot = view
		x.side.SetRoot(view)
	}
}

// primaryKey is the footer's primary action, bound to what it shows: Stop while a reply streams, Send while there is
// something to send, Allow with its own shortcut while a question waits and the composer is empty, and none otherwise,
// because the footer shows only actions that can run. It never says Send for an action that allows. The palette reads it
// in a binding, which follows the chat and the composer.
func (x *ExtensionChat) primaryKey() *design.KeyHint {
	x.follow()
	draft := x.draft.Get()
	x.footerRun = nil
	switch {
	case x.streaming() && x.spec.Stop != nil:
		x.footerRun = func() { x.spec.Stop(x.host) }
		return &design.KeyHint{Title: "Stop", Emphasized: true}
	case x.canSend(strings.TrimSpace(draft)) && !x.sendBlocked():
		x.footerRun = func() { x.send(x.draft.Peek()) }
		return &design.KeyHint{Title: "Send", Key: palette.KeyLabel("↵"), Emphasized: true}
	case x.requestNeedsReading():
		x.footerRun = func() { x.openWaitingRequest(x.host) }
		return &design.KeyHint{Title: showFullRequestTitle, Key: palette.KeyLabel("⌃I"), Emphasized: true}
	case x.canAllow():
		token := x.waitingQuestionToken()
		x.footerRun = func() { x.allowQuestion(x.host, token) }
		hint := x.allowHint(token)
		return &hint
	}
	return nil
}
