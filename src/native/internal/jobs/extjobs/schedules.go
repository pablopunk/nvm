package extjobs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/store"
)

// SchedulePrefix starts the ID of every job a run-time schedule owns: "schedule.<extension id>.<key>". It differs from
// JobPrefix so that the trigger sync, which owns the jobs of declared commands, never removes them.
const SchedulePrefix = "schedule."

// scheduleDocument is the saved file: the schedules of each extension, by key.
type scheduleDocument struct {
	Schedules map[string]map[string]api.Schedule `json:"schedules"`
}

// ScheduleDocument registers the file the schedules are saved in, extension-schedules.json, in s.
func ScheduleDocument(s *store.Store) *store.Collection[scheduleDocument] {
	return store.Doc(s, "extension-schedules.json", 1, func() scheduleDocument {
		return scheduleDocument{Schedules: map[string]map[string]api.Schedule{}}
	})
}

// ScheduleBook keeps the schedules extensions register at run time and keeps a job for each unpaused one. The saved
// file is the book's memory, so the jobs come back at the next launch whether or not the extension is opened. It
// implements the schedules service's host side.
type ScheduleBook struct {
	registry Registry
	host     func() Host
	doc      *store.Collection[scheduleDocument]
	log      *logx.Logger
	mu       sync.Mutex
}

// NewScheduleBook returns a book that saves in doc and registers its jobs in registry. host returns nil while the
// extensions load; runs then skip.
func NewScheduleBook(registry Registry, host func() Host, doc *store.Collection[scheduleDocument], log *logx.Logger) *ScheduleBook {
	if log == nil {
		log = logx.Default()
	}
	return &ScheduleBook{registry: registry, host: host, doc: doc, log: log}
}

// Restore registers a job for every saved schedule. Call it once the scheduler runs.
func (b *ScheduleBook) Restore() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for extensionID, schedules := range b.load().Schedules {
		for key, schedule := range schedules {
			b.register(extensionID, key, schedule)
		}
	}
}

// Set saves the schedule under key for the extension and makes its job match: registered when it is not paused, and
// not registered when it is. A new key past api.MaxSchedules is refused.
func (b *ScheduleBook) Set(extensionID, key string, schedule api.Schedule) error {
	if err := schedule.Validate(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	held := b.load().Schedules[extensionID]
	if _, replaces := held[key]; !replaces && len(held) >= api.MaxSchedules {
		return fmt.Errorf("an extension may hold %d schedules", api.MaxSchedules)
	}
	if err := b.save(func(d *scheduleDocument) {
		if d.Schedules[extensionID] == nil {
			d.Schedules[extensionID] = map[string]api.Schedule{}
		}
		d.Schedules[extensionID][key] = schedule
	}); err != nil {
		return err
	}
	b.register(extensionID, key, schedule)
	return nil
}

// Remove drops the schedule and its job, and reports whether there was one. When the file cannot be saved the job
// stays, so it keeps matching the saved schedule that comes back at the next launch.
func (b *ScheduleBook) Remove(extensionID, key string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, held := b.load().Schedules[extensionID][key]; !held {
		return false, nil
	}
	if err := b.save(func(d *scheduleDocument) {
		delete(d.Schedules[extensionID], key)
		if len(d.Schedules[extensionID]) == 0 {
			delete(d.Schedules, extensionID)
		}
	}); err != nil {
		return false, err
	}
	b.registry.Unregister(scheduleJobID(extensionID, key))
	return true, nil
}

// RemoveExtension drops every schedule of an extension and their jobs, such as when the extension is uninstalled.
func (b *ScheduleBook) RemoveExtension(extensionID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	held := b.load().Schedules[extensionID]
	if len(held) == 0 {
		return nil
	}
	if err := b.save(func(d *scheduleDocument) { delete(d.Schedules, extensionID) }); err != nil {
		return err
	}
	for key := range held {
		b.registry.Unregister(scheduleJobID(extensionID, key))
	}
	return nil
}

// List is the extension's schedules in key order, each with what its job reports.
func (b *ScheduleBook) List(extensionID string) []api.ScheduleEntry {
	b.mu.Lock()
	held := b.load().Schedules[extensionID]
	b.mu.Unlock()
	snapshots := map[string]jobs.Snapshot{}
	for _, snap := range b.registry.Snapshot() {
		if strings.HasPrefix(snap.ID, SchedulePrefix) {
			snapshots[snap.ID] = snap
		}
	}
	entries := make([]api.ScheduleEntry, 0, len(held))
	for key, schedule := range held {
		entry := api.ScheduleEntry{Key: key, Schedule: schedule}
		if snap, ok := snapshots[scheduleJobID(extensionID, key)]; ok {
			entry.NextRunAt, entry.LastRunAt, entry.LastError, entry.Running = snap.NextRunAt, snap.LastFinished, snap.LastError, snap.Running
		}
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(a, c api.ScheduleEntry) int { return strings.Compare(a.Key, c.Key) })
	return entries
}

// register makes the job of one schedule match it. The caller holds b.mu.
func (b *ScheduleBook) register(extensionID, key string, schedule api.Schedule) {
	id := scheduleJobID(extensionID, key)
	if schedule.Paused {
		b.registry.Unregister(id)
		return
	}
	var triggers []jobs.Trigger
	for _, declared := range schedule.Triggers {
		if mapped, _, ok := mapTrigger(id, 0, declared, ""); ok {
			triggers = append(triggers, mapped)
		}
	}
	def := jobs.Definition{
		ID: id, Title: schedule.Title, Owner: jobs.OwnerExtension, Scope: extensionID, Triggers: triggers,
		Budget: jobs.Budget{Timeout: scheduleRunTimeout},
		Run:    b.runner(extensionID, schedule),
	}
	if err := b.registry.Register(def); err != nil {
		b.log.Warn("extension.schedule.register.failed", logx.F{"job": id, "error": err.Error()})
	}
}

// scheduleRunTimeout bounds one scheduled run, such as a model call and the notes it writes.
const scheduleRunTimeout = 5 * time.Minute

// runner is the job's function: it runs the schedule's action on the extension as a background run, so an effect that
// asks the user is refused as for any trigger. A failure the extension reports fails the run.
func (b *ScheduleBook) runner(extensionID string, schedule api.Schedule) func(context.Context, jobs.Run) error {
	return func(ctx context.Context, run jobs.Run) error {
		host := b.host()
		if host == nil {
			return jobs.Skipped{Reason: errExtensionsLoading.Error()}
		}
		invocation := api.Invocation{Ref: schedule.Run, Launch: api.LaunchContext{
			Trigger:     triggerFor(schedule.Triggers, run),
			Reason:      publicReason(run, ""),
			StartedAtMs: run.StartedAt.UnixMilli(),
		}}
		_, failure, err := host.Run(effects.WithBackground(ctx), extensionID, invocation)
		if errors.Is(err, manager.ErrUnknownExtension) {
			return jobs.Skipped{Reason: err.Error()}
		}
		if err != nil {
			return err
		}
		if failure != nil {
			return failureError{failure: failure}
		}
		return nil
	}
}

func (b *ScheduleBook) load() scheduleDocument {
	d, err := b.doc.Load()
	if err != nil || d.Schedules == nil {
		return scheduleDocument{Schedules: map[string]map[string]api.Schedule{}}
	}
	return d
}

// save applies change to the saved document.
func (b *ScheduleBook) save(change func(*scheduleDocument)) error {
	return b.doc.Update(func(d *scheduleDocument) {
		if d.Schedules == nil {
			d.Schedules = map[string]map[string]api.Schedule{}
		}
		change(d)
	})
}

// scheduleJobID is the scheduler ID of one schedule of one extension.
func scheduleJobID(extensionID, key string) string {
	return SchedulePrefix + extensionID + "." + key
}
