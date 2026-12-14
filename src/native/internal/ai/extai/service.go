package extai

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Deps are the ports the calls use. Client returns the backend client of the account, or nil when it is signed out.
// Connected reports the same state without a client. Account names the signed-in account, "" when none; without it
// no route is reused across calls. Home stands for a leading "~" in attachment paths.
type Deps struct {
	Client    func() *backend.Client
	Connected func() bool
	Account   func() string
	Clock     platform.Clock
	Clipboard platform.Clipboard
	Files     platform.FS
	OCR       *ocr.Service
	Home      string
}

// Service makes the model calls. It is safe for concurrent use.
type Service struct {
	deps   Deps
	routes resolvedRoutes
}

// New returns the call service over deps.
func New(deps Deps) *Service {
	return &Service{deps: deps}
}

// Available reports whether the account is signed in and can make calls.
func (s *Service) Available() bool {
	return s.deps.Connected != nil && s.deps.Connected()
}

func (s *Service) client() *backend.Client {
	if s.deps.Client == nil {
		return nil
	}
	return s.deps.Client()
}

// Warm resolves the route of the tier in options and opens the connection to the backend, so the calls of the next
// minutes skip the route lookup and the handshake. A route resolved within routeReuse is already warm.
func (s *Service) Warm(ctx context.Context, options api.AIOptions) error {
	tier, err := TierOf(options.Model)
	if err != nil {
		return err
	}
	if !s.Available() {
		return chat.ErrNotSignedIn
	}
	ctx, cancel := withDeadline(ctx, s.deps.Clock, CallTimeout)
	defer cancel()
	key, keyed := s.keyOf(tier)
	route := chat.NewRoute(s.client, tier)
	if keyed {
		var reused bool
		if route, reused = s.routes.route(key, s.deps.Clock.Now()); reused {
			return nil
		}
	}
	if err := route.Warm(ctx); err != nil {
		return callError(ctx, err)
	}
	if keyed {
		current, _ := s.keyOf(tier)
		s.routes.remember(key, current, route, s.deps.Clock.Now())
	}
	return nil
}

// Call is one model call. History holds the earlier turns of a session and is empty for a one-shot call.
type Call struct {
	Options api.AIOptions
	Prompt  string
	History []backend.Message
}

// Completed is a reply that finished: its text, and the user turn that asked it, which a session keeps.
type Completed struct {
	Text   string
	Prompt backend.Message
}

// Complete sends call and waits for the whole reply.
func (s *Service) Complete(ctx context.Context, call Call) (Completed, error) {
	reply, err := s.Open(ctx, call, CallTimeout)
	if err != nil {
		return Completed{}, err
	}
	defer reply.Close()
	var text strings.Builder
	for {
		piece, err := reply.Next()
		if errors.Is(err, io.EOF) {
			return Completed{Text: text.String(), Prompt: reply.Prompt()}, nil
		}
		if err != nil {
			return Completed{}, err
		}
		text.WriteString(piece)
	}
}

// Open sends call and returns the reply as it streams. The reply ends after timeout, and Close releases it.
func (s *Service) Open(ctx context.Context, call Call, timeout time.Duration) (*Reply, error) {
	if !s.Available() {
		return nil, chat.ErrNotSignedIn
	}
	tier, err := TierOf(call.Options.Model)
	if err != nil {
		return nil, err
	}
	ctx, cancel := withCallDeadline(ctx, s.deps.Clock, timeout, call.Options.DeadlineUnixMs)
	if err := ctx.Err(); err != nil {
		cancel()
		return nil, callError(ctx, err)
	}
	turn, err := s.compose(ctx, call)
	if err != nil {
		cancel()
		return nil, callError(ctx, err)
	}
	key, keyed := s.keyOf(tier)
	route, reused := chat.NewRoute(s.client, tier), false
	if keyed {
		route, reused = s.routes.route(key, s.deps.Clock.Now())
	}
	stream, err := route.Stream(ctx, turn.messages)
	if err != nil {
		if keyed {
			s.routes.forget(key)
		}
		cancel()
		return nil, callError(ctx, err)
	}
	if keyed && !reused {
		current, _ := s.keyOf(tier)
		s.routes.remember(key, current, route, s.deps.Clock.Now())
	}
	return &Reply{ctx: ctx, cancel: cancel, stream: stream, prompt: turn.prompt}, nil
}

// composed is the request one call sends: its messages, and the user turn a session keeps.
type composed struct {
	messages []backend.Message
	prompt   backend.Message
}

// compose reads the attachments of call and builds the messages it sends.
func (s *Service) compose(ctx context.Context, call Call) (composed, error) {
	attachments := call.Options.Attachments
	if len(attachments) > MaxAttachments {
		attachments = attachments[:MaxAttachments]
	}
	content, err := s.readAttachments(ctx, attachments, false)
	if err != nil {
		return composed{}, err
	}
	prompt := promptWithContext(call.Prompt, content.text())
	var messages []backend.Message
	if call.Options.System != "" {
		messages = append(messages, backend.Message{Role: backend.RoleSystem, Content: backend.TextContent(call.Options.System)})
	}
	messages = append(messages, call.History...)
	messages = append(messages, userMessage(prompt, content.images))
	return composed{messages: messages, prompt: backend.Message{Role: backend.RoleUser, Content: backend.TextContent(prompt)}}, nil
}
