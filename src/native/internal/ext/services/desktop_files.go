package services

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/files"
)

// serveDesktopFiles answers the files service: opening and revealing files in other apps, finding files, and
// describing, previewing and naming them. Paths must be absolute or start with "~/" for the home folder, so a relative name never resolves against the app's
// working folder.
func (h *Handler) serveDesktopFiles(ctx context.Context, call protocol.ServiceCall) (any, error) {
	if err := h.require(api.CapabilityDesktopFiles); err != nil {
		return nil, err
	}
	switch call.Op {
	case protocol.OpOpen, protocol.OpReveal:
		return nil, h.openOrRevealPath(call)
	case protocol.OpFind:
		return h.findFiles(ctx, call.Args)
	case protocol.OpMetadata:
		return h.fileMetadata(call.Args)
	case protocol.OpThumbnail:
		return h.fileThumbnail(call.Args)
	case protocol.OpFileURL:
		return h.fileURLOf(call.Args)
	case protocol.OpOpenWithApps:
		return h.openWithApps(ctx, call.Args)
	case protocol.OpWriteBytes:
		return h.writeBytes(ctx, call.Args)
	case protocol.OpWriteText:
		return h.writeText(ctx, call.Args)
	case protocol.OpMove:
		return h.moveFile(ctx, call.Args)
	case protocol.OpTrash:
		return nil, h.trashFile(ctx, call.Args)
	case protocol.OpReadText:
		return h.readText(call.Args)
	case protocol.OpQuickLook:
		return nil, h.quickLookFile(ctx, call.Args)
	case protocol.OpOpenWith:
		return nil, h.openWithApp(call.Args)
	case protocol.OpDisplayPath:
		return h.displayPathOf(call.Args)
	case protocol.OpIndexedRoots, protocol.OpIndexSnapshot, protocol.OpReindex, protocol.OpIndexRecent, protocol.OpSearchIndex, protocol.OpIndexStatus:
		return h.serveFileIndex(ctx, call)
	}
	return nil, invalid("desktop.files has no operation %q", call.Op)
}

func (h *Handler) openOrRevealPath(call protocol.ServiceCall) error {
	if h.deps.Shell == nil {
		return unavailable("files are not available in this build")
	}
	path, err := h.userPathArg(call.Args)
	if err != nil {
		return err
	}
	if !h.actions.allow() {
		return rateExceeded("file opens")
	}
	if call.Op == protocol.OpReveal {
		return h.deps.Shell.Reveal(path)
	}
	return h.deps.Shell.OpenPath(path)
}

// userPathArg is the path a call names, absolute or under the home folder as "~/...".
func (h *Handler) userPathArg(raw json.RawMessage) (string, error) {
	var args protocol.PathArgs
	if err := decodeArgs(raw, &args); err != nil {
		return "", err
	}
	return h.userPath(args.Path)
}

// userPath resolves a leading "~" to the home folder and refuses any path that is still relative, so a relative name
// never resolves against the app's working folder.
func (h *Handler) userPath(raw string) (string, error) {
	path := files.ExpandUserPath(h.deps.Home, raw)
	if !filepath.IsAbs(path) {
		return "", invalid("a file path must be absolute or start with ~/")
	}
	return filepath.Clean(path), nil
}
