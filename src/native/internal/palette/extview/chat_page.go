package extview

import (
	"cmp"
	"maps"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/palette/aichat"
	"github.com/pablopunk/nvm/native/internal/search"
)

// chatPage draws a chat view with the host's chat renderer. Send, Stop and the tier picker run the view's handlers, and
// the view's reply replaces what is shown, as a form's submit does.
func (s *Session) chatPage() *palette.View {
	if s.chatRenderer == nil {
		s.chatRenderer = aichat.NewExtensionChat(s.replyRenderer(), s.now)
		s.chatRenderer.SpecFrom(s.chatSpec)
	}
	s.chatRenderer.SetSpec(s.chatSpec())
	page := s.chatRenderer.View()
	page.TitleFn = s.currentViewTitle
	if s.extID == aichats.ID && s.deps.ChatExited != nil {
		if id, ok := aichats.SubmitChatID(s.view.Chat.Submit); ok {
			leave, hide := page.OnLeave, page.OnHide
			page.OnLeave = func() {
				if leave != nil {
					leave()
				}
				s.deps.ChatExited(id)
			}
			page.OnHide = func() {
				if hide != nil {
					hide()
				}
				s.deps.ChatExited(id)
			}
		}
	}
	return page
}

// currentViewTitle is the view's title as the host last sent it: a refresh can rename a chat the page already shows.
func (s *Session) currentViewTitle() string {
	return s.view.Title
}

// now reads the session clock, the zero time when the host gave none.
func (s *Session) now() time.Time {
	if s.deps.Clock == nil {
		return time.Time{}
	}
	return s.deps.Clock.Now()
}

// replyRenderer is the Markdown drawer for replies, or plain text when the host gave none.
func (s *Session) replyRenderer() func(src func() string, done func() bool) {
	if s.deps.Reply != nil {
		return s.deps.Reply
	}
	return func(src func() string, _ func() bool) { ui.Text(src).Style(style.FontSize(13)) }
}

// chatAnswering reports whether the chat store still runs a turn of the built-in's chat this page shows. The store is
// the truth here, as for a waiting question: between a call and its row the transcript shows nothing running.
func (s *Session) chatAnswering() bool {
	id, ok := aichats.SubmitChatID(s.view.Chat.Submit)
	return ok && s.extID == aichats.ID && s.deps.Chats != nil && s.deps.Chats.Answering(id)
}

// chatSpec turns the view's chat into what the renderer draws, with its handlers bound to this session.
func (s *Session) chatSpec() aichat.ExtensionChatSpec {
	spec := s.view.Chat
	out := aichat.ExtensionChatSpec{
		Title:            s.view.Title,
		Messages:         chatMessages(spec.Messages, s.now()),
		Placeholder:      spec.Placeholder,
		Draft:            spec.Draft,
		DraftAttachments: chat.Attachments{Images: chatImages(spec.DraftImages), Files: chat.FilesFromAPI(spec.DraftFiles)},
		Answering:        s.chatAnswering(),
		Tier:             chatTier(spec.Tier),
		Actions:          s.pageActions,
		Attach:           spec.Attach,
		AttachFiles:      spec.AttachFiles,
		PickFiles:        s.deps.PickFiles,
		PasteImages:      s.deps.PasteImages,
		CopyMessage:      s.messageCopier(),
	}
	if s.chatCopies != nil && out.CopyMessage != nil {
		out.CopyRevision = s.chatCopies.identity
	}
	if spec.Side != nil {
		out.Side = s.chatSide
	}
	out.Host = s.attachHost
	if spec.Submit != nil {
		submit := *spec.Submit
		out.Send = func(h search.Host, text string, attached chat.Attachments, failed func()) {
			s.sendFailed = failed
			s.submit(h, api.Invocation{Ref: submit, Form: api.FormValues{"message": {Kind: api.FormText, Text: text}},
				Images: apiChatImages(attached.Images), Files: chat.APIFiles(attached.Files)}, s.settleFailedSubmit)
		}
	}
	if s.allowsShownCalls() {
		out.Allow = s.allowShownQuestion
		out.AllowLasting = s.allowShownQuestionLasting
		s.showOfferedScopes(out.Messages)
		out.QuestionWaits = s.storeWaitsOnQuestion
		out.KeyboardAllow = s.deps.KeyboardAllow
	}
	if spec.Stop != nil {
		stop := *spec.Stop
		out.Stop = func(h search.Host) { s.submit(h, api.Invocation{Ref: stop}, nil) }
	}
	if spec.OnTier != nil {
		onTier := *spec.OnTier
		out.ChooseTier = func(h search.Host, tier chat.Tier) {
			ref := onTier
			ref.Args = maps.Clone(onTier.Args)
			if ref.Args == nil {
				ref.Args = map[string]string{}
			}
			ref.Args["tier"] = string(tier)
			s.submit(h, api.Invocation{Ref: ref}, nil)
		}
	}
	return out
}

// chatSide is the side page of a chat view: a palette page over the view's side, built once and kept, so its search and
// cursor survive the renders. Each render hands the page the side the owner returned.
func (s *Session) chatSide() *palette.View {
	side := *s.view.Chat.Side
	owner := s.chatSideOwner()
	if s.chatSideSession == nil || s.chatSideSession.extID != owner {
		s.chatSideSession = NewSession(s.deps, owner, side)
		s.chatSidePage = s.chatSideSession.Palette()
		return s.chatSidePage
	}
	s.chatSideSession.Replace(side)
	return s.chatSidePage
}

// chatSideOwner is the extension the side's rows run in. The preview of a builder chat shows another extension's rows, so
// they must run there; only a built-in may name another extension.
func (s *Session) chatSideOwner() string {
	if named := s.view.Chat.SideExtension; named != "" && api.IsBuiltInID(s.extID) {
		return named
	}
	return s.extID
}

// apiChatImages maps the pictures a user attached to a message to the API's data URLs, which a submit carries.
func apiChatImages(images []chat.Image) []api.ChatImage {
	out := make([]api.ChatImage, 0, len(images))
	for _, image := range images {
		out = append(out, api.ChatImage{Title: image.Name, DataURL: "data:" + image.MimeType + ";base64," + image.Data})
	}
	return out
}

// chatMessages maps the view's messages to transcript entries. A user turn keeps its pictures, a tool row keeps its
// outcome, and a system line shows as a note.
func chatMessages(messages []api.ChatMessage, now time.Time) []chat.Message {
	out := make([]chat.Message, 0, len(messages))
	for _, m := range messages {
		out = append(out, chatMessage(m, now))
	}
	return out
}

// chatMessage maps one view message to a transcript entry.
func chatMessage(m api.ChatMessage, now time.Time) chat.Message {
	switch {
	case m.Tool != nil:
		return chat.Message{Author: chat.AuthorTool, Status: toolStatus(m.Tool.Status), At: now, Tool: &chat.ToolRun{
			CallID: m.Tool.CallID, Name: m.Tool.Name, Label: cmp.Or(m.Tool.Label, m.Tool.Name), Input: m.Tool.Detail, Outcome: m.Tool.Result,
			ApprovalToken: m.Tool.ApprovalToken,
		}}
	case m.Role == "user":
		return chat.Message{Author: chat.AuthorUser, Text: m.Content, Images: chatImages(m.Images), Files: chat.FilesFromAPI(m.Files), At: now, Status: chat.StatusComplete}
	case m.Role == "system":
		return chat.Message{Author: chat.AuthorNotice, Notice: &chat.Notice{Title: noticeTitle(m.Title), Message: m.Content}, At: now}
	}
	status := chat.StatusComplete
	if m.Streaming {
		status = chat.StatusStreaming
	}
	return chat.Message{Author: chat.AuthorAssistant, Text: m.Content, Reasoning: m.Thinking, Status: status, At: now}
}

// toolStatus maps a tool row's status word to the transcript's status.
func toolStatus(status string) chat.Status {
	switch status {
	case "running":
		return chat.StatusRunning
	case "waiting":
		return chat.StatusAwaiting
	case "failed":
		return chat.StatusFailed
	}
	return chat.StatusComplete
}

// chatImages maps the pictures of a user turn, which arrive as data URLs.
func chatImages(images []api.ChatImage) []chat.Image {
	out := make([]chat.Image, 0, len(images))
	for _, image := range images {
		mime, data := splitDataURL(image.DataURL)
		out = append(out, chat.Image{Name: image.Title, MimeType: mime, Data: data})
	}
	return out
}

// chatTier maps the view's tier to the chat tier; an empty tier is smart, as the API says.
func chatTier(tier api.ModelTier) chat.Tier {
	if tier == api.ModelFast {
		return chat.TierFast
	}
	return chat.TierSmart
}

// splitDataURL returns the media type and the base64 payload of a data URL. A value that is not one has no type and
// keeps its text as the payload, so the picture simply does not draw.
func splitDataURL(dataURL string) (mime, data string) {
	const prefix = "data:"
	const marker = ";base64,"
	rest, ok := strings.CutPrefix(dataURL, prefix)
	if !ok {
		return "", dataURL
	}
	mime, data, ok = strings.Cut(rest, marker)
	if !ok {
		return "", dataURL
	}
	return mime, data
}

// attachHost gives a session that was built without a host one, the first time its chat page draws, and starts its
// background work, such as the refresh that fills a loading view in. A session opened with Open already has its host.
func (s *Session) attachHost(h search.Host) {
	if s.host != nil {
		return
	}
	s.host = h
	s.start()
}

// noticeTitle is the title of a system row: the title the message names, or Note.
func noticeTitle(title string) string {
	if title == "" {
		return "Note"
	}
	return title
}
