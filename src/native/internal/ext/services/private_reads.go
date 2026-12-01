package services

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// servicesThatReadPrivateData are the services whose answers, data or failure, may hold private data: the clipboard
// and its history, secrets, files, the selection and the screen. A call to one of them made under an AI turn's dispatch
// marks the dispatch private.
var servicesThatReadPrivateData = map[string]bool{
	protocol.ServiceClipboardHistory: true, protocol.ServiceSecrets: true, protocol.ServiceDesktopClipboard: true,
	protocol.ServiceDesktopFiles: true, protocol.ServiceDesktopSelection: true, protocol.ServiceOCR: true,
}

// markWhatTheCallRead marks the private-read record ctx carries when call is to a service that reads private data.
func markWhatTheCallRead(ctx context.Context, call protocol.ServiceCall) {
	if servicesThatReadPrivateData[call.Service] {
		protocol.MarkPrivateRead(ctx)
	}
}
