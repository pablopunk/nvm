package aichat

import (
	"slices"
	"strings"
	"time"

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
// picker. Attach with PickImages shows the picture control. Side returns the page drawn beside the
// transcript, or nil for none. Actions are the view's action panel rows. Placeholder is the composer's prompt, and Draft the text it starts with.
type ExtensionChatSpec struct {
	Title       string
	Messages    []chat.Message
	Placeholder string
	Draft       string
	// Answering marks a turn that still runs where the transcript shows nothing running, such as while a call prepares.
	Answering  bool
	Tier       chat.Tier
	Attach     bool
	PickImages func(done func([]chat.Image))
	// PasteImages reads the picture on the clipboard when a paste carries no text: nil when there is none, with the copy
	// of the problem when one could not be taken. Nil leaves pastes to the text alone.
	PasteImages func() ([]chat.Image, string)
	// Send hands a message to the owner, which calls failed when the message could not be sent.
	Send  func(h search.Host, text string, images []chat.Image, failed func())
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
	// Host receives the palette host each frame the transcript draws, so the owner can start work that needs it.
	Host func(h search.Host)
}

// ExtensionChat draws an extension's chat view with the host's transcript, reasoning and tool rows, and composer. It
// keeps what the user opened, typed and attached between frames, so the owner replaces its spec on every render.
type ExtensionChat struct {
	spec          ExtensionChatSpec
	presentation  chatPresentation
	page          *page
	draft         string
	draftSeeded   bool
	images        []chat.Image
	input         ui.Handle
	host          search.Host
	side          *palette.Side
	sideRoot      *palette.View
	previewHidden bool
	specFrom      func() ExtensionChatSpec
	wasBusy       bool
	copyRevision  *byte
	copyActions   []search.Action
	// drawnAllowToken is the question whose Allow the activity row drew in the last frame, the one ⌘Enter answers.
	drawnAllowToken string
	// answersHadKeyboard marks that one of the waiting question's answer buttons had the keyboard in the last frame.
	answersHadKeyboard bool
	// composing marks an input method's marked text in the composer, which the draft holds only once it is committed.
	composing bool
	// footerRun is the footer's primary action as primaryKey drew it this frame, bound to what the footer showed.
	footerRun func()
}

// NewExtensionChat returns the renderer. reply draws a reply's Markdown and now reads the clock for the progress rows.
func NewExtensionChat(reply func(c *ui.Context, src string, streaming bool), now func() time.Time) *ExtensionChat {
	return &ExtensionChat{page: newPage(renderDeps{Reply: reply, Now: now}), presentation: presentChat(nil)}
}

// SetSpec replaces what the view shows with spec, as the owner does after each render.
func (x *ExtensionChat) SetSpec(spec ExtensionChatSpec) {
	x.spec = spec
	x.seedDraftOnce(spec.Draft)
	x.presentation = presentChatInto(spec.Messages, x.presentation.visible)
}

// seedDraftOnce puts the view's draft in an untouched composer the first time the view brings one; later specs, such as a
// refreshed transcript, never overwrite what the user typed.
func (x *ExtensionChat) seedDraftOnce(draft string) {
	if x.draftSeeded || draft == "" {
		return
	}
	x.draftSeeded = true
	if x.draft == "" {
		x.draft = draft
	}
}

// SpecFrom makes the view read its spec from fn at every frame, so a view the owner changed between renders, such as a
// refreshed transcript, draws its current state without the owner rebuilding the page.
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

// body draws the transcript and the composer on the pane's own surface.
func (x *ExtensionChat) body(c *ui.Context, h search.Host) {
	x.host = h
	if x.specFrom != nil {
		x.SetSpec(x.specFrom())
	}
	if x.spec.Host != nil {
		x.spec.Host(h)
	}
	k := design.Tokens(c)
	x.refocusWhenAReplyEnds()
	x.refocusWhenTheAnswersGoAway()
	x.drawnAllowToken = ""
	ui.Column(c).Grow(1).FillHeight().MinHeight(0).Padding(design.Inset, design.Inset, 0, design.Inset).Children(func() {
		x.transcript(c)
		x.activity(c)
		x.composer(c, k)
	})
}

// refocusWhenAReplyEnds gives the keyboard back to the composer when a reply finishes or stops to ask, so the user can
// answer at once, as 1.x does. Something else may have taken it while the reply ran: a tool that opened the browser, a
// click. The side page keeps it when the user gave it there, and an open action menu keeps it: closing the menu gives
// the keyboard back to the composer.
func (x *ExtensionChat) refocusWhenAReplyEnds() {
	busy := x.streaming()
	if x.wasBusy && !busy && !x.side.Focused() && !x.actionMenuOwnsKeyboard() {
		x.input.Focus()
	}
	x.wasBusy = busy
}

// refocusWhenTheAnswersGoAway gives the keyboard to the composer as soon as the question whose Allow the user reached
// with Tab is answered or goes away, so it never stays on a button that is gone until the reply ends.
func (x *ExtensionChat) refocusWhenTheAnswersGoAway() {
	if x.answersHadKeyboard && !x.canAllow() {
		x.input.Focus()
	}
	x.answersHadKeyboard = false
}

// actionMenuOwnsKeyboard reports whether the palette's action menu is open over the chat.
func (x *ExtensionChat) actionMenuOwnsKeyboard() bool {
	menu, ok := x.host.(search.ActionMenuHost)
	return ok && menu.ActionMenuOpen()
}

// composerLabel names the composer for assistive technology.
const composerLabel = "Message"

// composer is the lens under the transcript: pictures, the input, and its attachment control.
func (x *ExtensionChat) composer(c *ui.Context, k *design.TokenSet) {
	placeholder := x.spec.Placeholder
	if placeholder == "" {
		placeholder = "Message AI"
	}
	card := ui.Column(c).Key("chat-composer").MinHeight(design.ControlHeight).Radius(design.ControlRadius)
	design.Lens(card, k).Children(func() {
		if len(x.images) > 0 {
			attachmentsRow(c, x.images, x.removeImage)
		}
		input := ui.TextAreaBase(c, &x.draft).Bind(&x.input).Lines(1, 6).Placeholder(placeholder).
			PlaceholderColor(k.Tertiary).FontSize(13).TextColor(k.Strong).Padding(8, design.ControlPad).
			OnTextKey(x.composerKey).Label(composerLabel)
		if x.pastesImages() {
			input.OnPaste(x.pasteImages)
		}
		x.composing = input.Composing()
		if x.attaches() {
			ui.Row(c).Padding(0, 6, 6, 6).AlignItems(ui.Center).Gap(4).Children(func() {
				attachButton(c, x.spec.PickImages, x.addImages)
			})
		}
	})
}

// attaches reports whether the composer offers pictures: the view asked for them and the host can read them.
func (x *ExtensionChat) attaches() bool {
	return x.spec.Attach && x.spec.PickImages != nil
}

// pastesImages reports whether a paste may attach the clipboard's picture: the view takes pictures and the host reads them.
func (x *ExtensionChat) pastesImages() bool {
	return x.spec.Attach && x.spec.PasteImages != nil
}

// pasteImages takes a paste that carries no text when the clipboard holds a picture, and attaches it to the next message.
// A paste with text, or with nothing the host can read, goes on as typed text.
func (x *ExtensionChat) pasteImages(text string) bool {
	if text != "" {
		return false
	}
	images, problem := x.spec.PasteImages()
	if len(images) == 0 {
		if problem != "" && x.host != nil {
			x.host.Toast(problem)
		}
		return problem != ""
	}
	x.addImages(images)
	return true
}

// addImages attaches pictures to the next message, as many as the limits allow, and says which limit refused the rest.
// The composer takes the keyboard back, as the chooser that picked them took it away.
func (x *ExtensionChat) addImages(incoming []chat.Image) {
	kept, problem := chat.AddImages(x.images, incoming)
	x.images = kept
	x.input.Focus()
	if problem != "" && x.host != nil {
		x.host.Toast(problem)
	}
}

// removeImage takes the picture at index off the next message.
func (x *ExtensionChat) removeImage(index int) {
	x.images = append(x.images[:index:index], x.images[index+1:]...)
}

// composerKey answers the composer's text: Enter sends what is typed, Shift+Enter breaks the line. Enter never allows a
// waiting question, so a stray or queued Enter cannot approve anything.
func (x *ExtensionChat) composerKey(key ui.TextKey) bool {
	if key.Key != ui.KeyEnter || key.Mods != 0 {
		return false
	}
	if x.send(key.Text()) {
		key.SetText("")
	}
	return true
}

// send hands the typed text and the attached pictures to the view. A message needs text or a picture: an empty or blank
// composer sends nothing and answers nothing.
func (x *ExtensionChat) send(typed string) bool {
	text := strings.TrimSpace(typed)
	if text == "" && len(x.images) == 0 {
		return false
	}
	if x.spec.Send == nil || x.sendBlocked() {
		return false
	}
	images := x.images
	x.page.list.ScrollToEnd()
	x.draft, x.images = "", nil
	x.spec.Send(x.host, text, images, func() { x.restoreUnsent(typed, images) })
	return true
}

// sendBlocked reports whether a message cannot be sent now: the host says the turn still runs, or the transcript shows
// a reply arriving with no question waiting.
func (x *ExtensionChat) sendBlocked() bool {
	return x.spec.Answering || (x.presentation.busy && !x.awaitingAnswer())
}

// restoreUnsent puts a message the owner could not send back in the composer, unless the user started another one.
func (x *ExtensionChat) restoreUnsent(typed string, images []chat.Image) {
	if x.draft == "" && len(x.images) == 0 {
		x.draft, x.images = typed, images
	}
}

func (x *ExtensionChat) canSend(text string) bool {
	return text != "" || len(x.images) > 0
}

func (x *ExtensionChat) awaitingAnswer() bool {
	return x.presentation.awaiting
}

// streaming reports whether the turn still runs and no question waits, which is when the view offers Stop and sends
// nothing: the newest message is arriving, a tool runs, or the turn answers between a call and its row.
func (x *ExtensionChat) streaming() bool {
	return x.presentation.busy || (x.spec.Answering && !x.presentation.awaiting)
}

func (x *ExtensionChat) hasTierPicker() bool { return x.spec.ChooseTier != nil }

// footerPrimary runs the footer's primary button: the action primaryKey bound when it drew the button, so a click on
// Allow answers the question the footer showed, never one that started to wait since.
func (x *ExtensionChat) footerPrimary() {
	if x.footerRun != nil {
		x.footerRun()
	}
}

// tierPicker names the tier the next reply uses. It is shown only when the view handles tier changes, and a press opens
// the native menu of the tiers. The backend's model and route names are never shown.
func (x *ExtensionChat) tierPicker(c *ui.Context) {
	if x.spec.ChooseTier == nil {
		return
	}
	chosen := design.Select(c, design.SelectData{
		Options:  tierTitles(),
		Selected: slices.Index(tierOrder, x.spec.Tier),
		Disabled: x.streaming(),
	})
	if chosen >= 0 {
		x.spec.ChooseTier(x.host, tierOrder[chosen])
	}
}

// actions are the view's action rows, the reasoning toggle before the tier row, then the preview toggle and focus rows
// when the view has a side page.
func (x *ExtensionChat) actions() []search.Action {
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
// page of the side is kept between frames, so its search and cursor survive, and it follows the view the owner returns.
func (x *ExtensionChat) sideFor() *palette.Side {
	if x.spec.Side == nil || x.previewHidden {
		return nil
	}
	view := x.spec.Side()
	if view == nil {
		return nil
	}
	if x.side == nil {
		x.side = palette.NewSide(view)
		x.input.Focus()
	} else if view != x.sideRoot {
		x.side.SetRoot(view)
	}
	x.sideRoot = view
	return x.side
}

// primaryKey is the footer's primary action, bound to what it shows: Stop while a reply streams, Send while there is
// something to send, Allow with its own shortcut while a question waits and the composer is empty, and none otherwise,
// because the footer shows only actions that can run. It never says Send for an action that allows.
func (x *ExtensionChat) primaryKey() *design.KeyHint {
	x.footerRun = nil
	switch {
	case x.streaming() && x.spec.Stop != nil:
		x.footerRun = func() { x.spec.Stop(x.host) }
		return &design.KeyHint{Title: "Stop", Emphasized: true}
	case x.canSend(strings.TrimSpace(x.draft)) && !x.sendBlocked():
		x.footerRun = func() { x.send(x.draft) }
		return &design.KeyHint{Title: "Send", Key: palette.KeyLabel("↵"), Emphasized: true}
	case x.canAllow():
		token := x.waitingQuestionToken()
		x.footerRun = func() { x.allowQuestion(x.host, token) }
		hint := x.allowHint(token)
		return &hint
	}
	return nil
}
