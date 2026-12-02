package services

import (
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/api/budget"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// Per-extension rates of the desktop services, as the extension API states them in package budget. Opening, launching,
// window moves and clipboard writes share one bucket; OCR and screen reads have their own, because one screen read holds
// a worker for seconds.
const (
	desktopActionsPerMinute = budget.DesktopActionsPerMinute
	processRunsPerMinute    = budget.ShellRunsPerMinute
	ocrReadsPerMinute       = budget.OCRReadsPerMinute
	screenReadsPerMinute    = budget.ScreenReadsPerMinute
	notificationsPerMinute  = budget.NotificationsPerMinute
)

// requireRun refuses a destructive call that does not run under a palette action, an AI conversation's program, whose
// gate asks the user in the chat, or an AI tool call that gate let through. A search or a root listing has no confirmation step, so it cannot
// remove the user's data.
func requireRun(ctxMethod, what string) error {
	if ctxMethod == protocol.MethodRun || ctxMethod == protocol.MethodProgram || ctxMethod == protocol.MethodAITool {
		return nil
	}
	return serviceError{
		failure: api.Failure{Code: api.CodePermission, Message: what + " runs only from a palette action the user confirmed"},
		cause:   api.ErrPermission,
	}
}

// requirePaletteAction refuses a call that does not run under a palette action the user chose. Unlike requireRun it
// refuses AI tool calls and programs too: their approval question does not show what such a call would write.
func requirePaletteAction(ctxMethod, what string) error {
	if ctxMethod == protocol.MethodRun {
		return nil
	}
	return serviceError{
		failure: api.Failure{Code: api.CodePermission, Message: what + " runs only from a palette action the user chose"},
		cause:   api.ErrPermission,
	}
}

// requirePaletteActionOrProgram refuses a call that runs neither under a palette action the user chose nor in the
// built-in AI's program, whose gate asks the user with the exact effect before it lets the call through. A search, a
// load, a background job and an extension's AI tool call are refused: none shows the user what the call would change.
func requirePaletteActionOrProgram(ctxMethod, what string) error {
	if ctxMethod == protocol.MethodRun || ctxMethod == protocol.MethodProgram {
		return nil
	}
	return serviceError{
		failure: api.Failure{Code: api.CodePermission, Message: what + " runs only from a palette action the user chose, or a change the user approved in the chat"},
		cause:   api.ErrPermission,
	}
}

// rateExceeded is the quota refusal of a desktop limiter.
func rateExceeded(what string) error {
	return quota(errors.New(what + " is rate limited; wait a minute and try again"))
}

// processBudgetExceeded is the quota refusal of the process limiter. It names the budget and says what to do instead,
// because an extension that scans many items meets it as a surprise.
func processBudgetExceeded() error {
	return quota(fmt.Errorf("process runs are rate limited to %d per minute; run one script that handles many items, or wait a minute and try again", processRunsPerMinute))
}
