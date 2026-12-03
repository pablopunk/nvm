package app

import (
	"context"
	"os"
	"runtime"
	"strings"

	appsbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/apps"
	"github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// The apps feature's lifecycle in the app: the services are built over the ports and the app's store, the saved list
// loads off the UI thread, and the running state is polled only while the palette is visible.

// startAppServices builds the apps services and starts loading the saved list. It runs before the palette exists, so
// the palette's show hook can use the services.
func (p *App) startAppServices() {
	var cache apps.Cache
	if p.store != nil {
		cache = apps.NewCollectionCache(apps.NewCacheDocument(p.store))
	}
	home, _ := os.UserHomeDir()
	p.appsvc = apps.NewServices(apps.ServicesOptions{
		Ports:            p.ports,
		Cache:            cache,
		Home:             home,
		Platform:         runtime.GOOS,
		UID:              os.Getuid(),
		NevermindAppPath: nevermindAppBundle(),
		Hooks: apps.IndexHooks{
			InvalidateRunning:      func() { p.appsvc.Running.Invalidate() },
			ScheduleRunningRefresh: func(reason string) { p.appsvc.Running.ScheduleRefresh(reason) },
			Indexed:                func(int) { p.onAppsChanged() },
			Error: func(err error) {
				logx.Default().Warn("apps.index.failed", logx.F{"error": err.Error()})
			},
		},
		Changed: p.onAppsChanged,
	})
	safego.Go("apps.cache", func(context.Context) { p.warmAppCatalog() })
}

// warmAppCatalog loads the saved snapshot before starting a scan, without delaying the palette's first paint.
func (p *App) warmAppCatalog() {
	if err := p.appsvc.Index.LoadCache(); err != nil {
		logx.Default().Warn("apps.cache.unreadable", logx.F{"error": err.Error()})
	}
	p.onAppsChanged()
	p.appsvc.Index.RequestRefresh()
}

// onAppsChanged marks app rows for refresh and invalidates future root searches only when the installed catalog
// changed. The current fixed query remains visible. Safe from any goroutine.
func (p *App) onAppsChanged() {
	if p.panel == nil {
		p.appCatalogRevision.Store(p.appsvc.Index.Revision())
		return
	}
	p.panel.Update(func() {
		p.rootRows.markPending(appsbuiltin.ID)
		revision := p.appsvc.Index.Revision()
		if revision != p.appCatalogRevision.Swap(revision) {
			if p.Palette != nil {
				p.ForgetCachedResults(isRootView)
			}
		}
		p.ReloadRows()
	})
}

// showApps runs when the palette is shown: the index refreshes (debounced), the running state refreshes, and the
// running state is polled every RunningPollInterval until the palette hides.
func (p *App) showApps() {
	if p.appsvc == nil {
		return
	}
	p.appsvc.Index.RequestRefresh()
	p.appsvc.Running.ScheduleRefresh("palette-shown")
	if p.stopAppPoll == nil {
		p.stopAppPoll = apps.Poll(p.ports.Clock, apps.RunningPollInterval, func() {
			p.appsvc.Running.ScheduleRefresh("visible-poll")
		})
	}
}

// hideApps runs when the palette hides: the running poll stops, so nothing polls while the palette is hidden.
func (p *App) hideApps() {
	if stop := p.stopAppPoll; stop != nil {
		p.stopAppPoll = nil
		stop()
	}
}

// appsSnapshot returns the apps the root's providers search: a copy of the index, taken on the UI thread, with one row
// per name as the palette shows them.
func (p *App) appsSnapshot() []apps.App {
	if p.appsvc == nil {
		return nil
	}
	return apps.DedupeAndSort(p.appsvc.Index.Apps())
}

// nevermindAppBundle returns the path of the .app this process runs from, or "" when it is not in a bundle.
func nevermindAppBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if i := strings.Index(exe, ".app/"); i >= 0 {
		return exe[:i+len(".app")]
	}
	if strings.HasSuffix(exe, ".app") {
		return exe
	}
	return ""
}

// shellApp is the platform's description of an app, for the Shell port.
func shellApp(a apps.App) platform.App {
	return platform.App{Name: a.Name, ID: a.ID, Path: a.Path}
}
