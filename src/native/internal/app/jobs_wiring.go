package app

import (
	"context"
	"log"
	"os"
	"sync"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/diag/timing"
	backgroundtasksbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/backgroundtasks"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/jobs/extjobs"
	"github.com/pablopunk/nvm/native/internal/jobs/hostjobs"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/search"
)

// startJobs builds the background scheduler, registers the host jobs and the sync that keeps the extension triggers
// in step with the running extensions. Its state is saved in the user store when this instance holds the store, and
// kept in memory otherwise. Quitting stops every trigger.
func (p *App) startJobs() {
	cfg := p.jobConfig()
	sched, err := jobs.New(cfg)
	if err != nil {
		log.Println("jobs:", err)
		return
	}
	p.background = sched
	p.registerHostJob(p.builderLearningJob())
	p.registerToolServerIdleSweep()
	if p.clip != nil {
		p.registerHostJob(hostjobs.ClipboardImageCleanup(p.clip.images, p.clip.history))
	}
	if p.chats != nil {
		p.registerHostJob(hostjobs.AIConversationCleanup(p.sweepAIConversations))
	}
	if p.updates != nil && p.updates.Supported() {
		p.registerHostJob(hostjobs.UpdateCheck(scheduledUpdateCheck(p.updates)))
	}
	home, _ := os.UserHomeDir()
	triggerCfg := extjobs.Config{Host: p.extensionTriggerHost, Registry: sched, Files: p.ports.FS, Home: home, FrontmostChanges: p.ports.FrontmostChanges, AppLifecycle: p.ports.AppLifecycle}
	triggers := extjobs.New(context.Background(), triggerCfg)
	p.registerHostJob(triggers.SyncJob())
	p.startSchedules(sched)
	stopForwarding := p.forwardClipboardChanges()
	p.stopJobs = sync.OnceFunc(func() {
		stopForwarding()
		triggers.Close()
		_ = sched.Close()
	})
	mygo.App.OnQuit(p.stopJobs)
}

func (p *App) jobConfig() jobs.Config {
	cfg := jobs.Config{Clock: p.ports.Clock, Log: logx.Default(), RunObserver: timing.JobRunObserver(p.commandTiming)}
	if p.userStore != nil && !p.userReadOnly {
		cfg.State = jobs.StateDocument(p.userStore)
	}
	return cfg
}

// registerHostJob adds one host job and logs a definition the scheduler refuses, which is a programming error.
func (p *App) registerHostJob(def jobs.Definition) {
	if err := p.background.Register(def); err != nil {
		log.Println("jobs:", err)
	}
}

// extensionTriggerHost is the extension manager as the trigger sync reads it. It is nil while extensions load.
func (p *App) extensionTriggerHost() extjobs.Host {
	if m := p.extensionManager(); m != nil {
		return m
	}
	return nil
}

// extensionsChanged asks the trigger sync to run now, after an extension was enabled, disabled, removed or reloaded.
func (p *App) extensionsChanged() {
	if p.background != nil {
		p.background.Emit(extjobs.SyncEvent, nil)
	}
}

// forwardClipboardChanges emits clipboard.changed when the newest history entry changes, so a clipboard trigger
// fires once per copy. It returns the function that stops forwarding.
func (p *App) forwardClipboardChanges() func() {
	if p.clip == nil {
		return func() {}
	}
	history := p.clip.history
	changes, cancel := history.Subscribe()
	stop := make(chan struct{})
	last := newestClipboardID(history)
	safego.Go("jobs.clipboard.forward", func(context.Context) {
		for {
			select {
			case <-stop:
				return
			case <-changes:
				if id := newestClipboardID(history); id != last {
					last = id
					p.background.Emit(extjobs.ClipboardChangedEvent, nil)
				}
			}
		}
	})
	return func() {
		cancel()
		close(stop)
	}
}

// newestClipboardID is the ID of the first history row, or "" when the history is empty.
func newestClipboardID(history *clipboard.History) string {
	entries := history.Find(clipboard.Query{Limit: 1})
	if len(entries) == 0 {
		return ""
	}
	return entries[0].ID
}

// backgroundTasksPage is the Background Tasks page the root's command opens. The Background Tasks built-in declares its
// rows, and the palette re-reads them while the page is open.
func (p *App) backgroundTasksPage() *palette.View {
	fallback := &palette.View{Title: "Background Tasks", Placeholder: "Search background tasks", EmptyTitle: "No background tasks registered.", Search: func(string) []search.Item { return nil }}
	return p.builtInOpenPage(backgroundtasksbuiltin.ID, fallback)
}

// startSchedules brings back the recurring runs extensions registered, as jobs of the scheduler. They need the user store
// to be saved; without one, extensions are told schedules are not available.
func (p *App) startSchedules(sched *jobs.Scheduler) {
	if p.userStore == nil || p.userReadOnly {
		return
	}
	p.schedules = extjobs.NewScheduleBook(sched, p.extensionTriggerHost, extjobs.ScheduleDocument(p.userStore), logx.Default())
	p.schedules.Restore()
}
