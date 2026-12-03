package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// appIconSize is the edge in pixels of the icons extensions receive; maxListedApps bounds one listing.
const (
	appIconSize   = 64
	maxListedApps = 500
)

func (h *Handler) serveDesktopApps(ctx context.Context, call protocol.ServiceCall) (any, error) {
	if err := h.require(api.CapabilityDesktopApps); err != nil {
		return nil, err
	}
	if h.deps.Shell == nil && h.deps.Apps == nil {
		return nil, unavailable("apps are not available in this build")
	}
	switch call.Op {
	case protocol.OpList:
		return h.installedApps()
	case protocol.OpSearch:
		return h.searchApps(call.Args)
	case protocol.OpLaunch:
		return nil, h.launchApp(ctx, call.Args)
	case protocol.OpIcon:
		return h.appIcon(call.Args)
	case protocol.OpFrontmost:
		return h.frontmostApp(ctx)
	case protocol.OpRunning:
		return h.runningPaths(ctx, call.Args)
	case protocol.OpQuit:
		return h.quitApp(ctx, call.Args, false)
	case protocol.OpForceQuit:
		return h.quitApp(ctx, call.Args, true)
	case protocol.OpForceQuittable:
		return h.forceQuittableApps(ctx)
	case protocol.OpQuitAll:
		return h.quitAllApps(ctx)
	case protocol.OpHideApp:
		return nil, h.hideApp(ctx, call.Args)
	case protocol.OpUninstallReview, protocol.OpUninstallTrash:
		return h.serveUninstall(call)
	}
	return nil, invalid("desktop.apps has no operation %q", call.Op)
}

// installedApps lists the installed apps as palette rows: one per name, sorted by name, at most maxListedApps.
func (h *Handler) installedApps() ([]api.App, error) {
	catalog, err := h.appCatalog()
	if err != nil {
		return nil, err
	}
	return apiApps(atMostListed(appfeature.DedupeAndSort(catalog))), nil
}

// searchApps finds, among every install the host lists, the ones whose name contains the query, exact names first;
// only then does the listing limit apply, so no app past it is missing from a search.
func (h *Handler) searchApps(raw json.RawMessage) ([]api.App, error) {
	var args protocol.QueryArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	catalog, err := h.appCatalog()
	if err != nil {
		return nil, err
	}
	return apiApps(atMostListed(appsNamed(catalog, args.Query))), nil
}

func (h *Handler) launchApp(ctx context.Context, raw json.RawMessage) error {
	var args protocol.PathArgs
	if err := decodeArgs(raw, &args); err != nil {
		return err
	}
	app, err := h.indexedApp(args.Path)
	if err != nil {
		return err
	}
	if !h.actions.allow() {
		return rateExceeded("app launches")
	}
	if h.deps.Shell == nil {
		return unavailable("apps cannot be launched in this build")
	}
	if err := h.admitDesktopEffect(ctx); err != nil {
		return err
	}
	err = h.deps.Shell.LaunchApp(app)
	if errors.Is(err, platform.ErrDenied) {
		return permissionDenied(err.Error())
	}
	if errors.Is(err, platform.ErrUnsupported) {
		return unavailable("%s", err.Error())
	}
	return err
}

func (h *Handler) appIcon(raw json.RawMessage) (protocol.IconResult, error) {
	var args protocol.PathArgs
	if err := decodeArgs(raw, &args); err != nil {
		return protocol.IconResult{}, err
	}
	app, err := h.indexedApp(args.Path)
	if err != nil {
		return protocol.IconResult{}, err
	}
	if h.deps.Shell == nil {
		return protocol.IconResult{}, nil
	}
	png, err := h.deps.Shell.AppIcon(app.Path, appIconSize)
	if err != nil || len(png) == 0 {
		return protocol.IconResult{}, nil
	}
	return protocol.IconResult{DataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), Found: true}, nil
}
