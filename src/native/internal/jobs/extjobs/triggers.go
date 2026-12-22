package extjobs

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/grants"
	"github.com/pablopunk/nvm/native/internal/jobs"
)

// fileWatch is a files.changed trigger the host watches: the event it emits, the roots it watches and the filter an
// event must pass. trigger is the declared trigger, handed to the run as its launch context.
type fileWatch struct {
	event   string
	roots   []string
	filter  fileFilter
	trigger api.Trigger
}

// mapTriggers turns a command's declared triggers into scheduler triggers and the folder watches they need. A trigger
// the host cannot run yet is left out; the rest of the command still runs.
func mapTriggers(jobID string, declared []api.Trigger, home string, gate triggerGate) ([]jobs.Trigger, []fileWatch) {
	var triggers []jobs.Trigger
	var watches []fileWatch
	for index, trigger := range declared {
		if !gate.allows(trigger.Type) {
			continue
		}
		mapped, watch, ok := mapTrigger(jobID, index, trigger, home)
		if !ok {
			continue
		}
		triggers = append(triggers, mapped)
		if watch != nil {
			watches = append(watches, *watch)
		}
	}
	return triggers, watches
}

// mapTrigger maps one declared trigger. It reports false for a trigger type the host does not run.
func mapTrigger(jobID string, index int, trigger api.Trigger, home string) (jobs.Trigger, *fileWatch, bool) {
	debounce := millis(trigger.DebounceMs)
	switch trigger.Type {
	case api.TriggerStartup:
		return jobs.Trigger{Kind: jobs.TriggerStartup, Delay: millis(trigger.DelayMs)}, nil, true
	case api.TriggerInterval:
		every, err := time.ParseDuration(trigger.Every)
		if err != nil {
			return jobs.Trigger{}, nil, false
		}
		return jobs.Trigger{Kind: jobs.TriggerInterval, Every: every, Delay: millis(trigger.DelayMs)}, nil, true
	case api.TriggerSchedule:
		return scheduleTrigger(trigger)
	case api.TriggerWake:
		return eventTrigger(jobs.EventWake, debounce), nil, true
	case api.TriggerLogin:
		return eventTrigger(jobs.EventLogin, debounce), nil, true
	case api.TriggerClipboardChanged:
		return eventTrigger(ClipboardChangedEvent, debounce), nil, true
	case api.TriggerAppFrontmostChange:
		return eventTrigger(FrontmostChangedEvent, debounce), nil, true
	case api.TriggerAppLaunched:
		return eventTrigger(AppLaunchedEvent, appEventDebounce(debounce)), nil, true
	case api.TriggerAppTerminated:
		return eventTrigger(AppTerminatedEvent, appEventDebounce(debounce)), nil, true
	case api.TriggerFilesChanged:
		roots := expandRoots(trigger.Roots, home)
		watch := fileWatch{
			event:   filesEventName(jobID, index, roots, trigger),
			roots:   roots,
			filter:  newFileFilter(trigger),
			trigger: trigger,
		}
		return eventTrigger(watch.event, debounce), &watch, true
	}
	return jobs.Trigger{}, nil, false
}

// triggerGate says which triggers the host runs for one extension: those whose event source this system has, and,
// for the triggers that report desktop data, only when the extension declared the capability they need. A trigger it
// refuses is left out, so a command never waits on an event that cannot come.
type triggerGate struct {
	granted      map[api.Capability]bool
	frontmost    bool
	appLifecycle bool
}

// triggerGateFor is the gate of an extension that declared capabilities, on this adapter's event sources.
func (a *Adapter) triggerGateFor(capabilities []api.Capability) triggerGate {
	return triggerGate{
		granted:      grants.Granted(capabilities),
		frontmost:    a.cfg.FrontmostChanges != nil,
		appLifecycle: a.cfg.AppLifecycle != nil,
	}
}

func (g triggerGate) allows(kind api.TriggerType) bool {
	switch kind {
	case api.TriggerAppFrontmostChange:
		return g.frontmost
	case api.TriggerAppLaunched, api.TriggerAppTerminated:
		return g.appLifecycle && g.granted[capabilityForAppEvents]
	}
	return true
}

// capabilityForAppEvents is what the app launch and quit triggers need: they name the apps the user runs.
const capabilityForAppEvents = api.CapabilityDesktopApps

// requiredBy is what the runs of a command with these triggers need its installation to still declare.
func (g triggerGate) requiredBy(declared []api.Trigger) []api.Capability {
	for _, trigger := range declared {
		if (trigger.Type == api.TriggerAppLaunched || trigger.Type == api.TriggerAppTerminated) && g.allows(trigger.Type) {
			return []api.Capability{capabilityForAppEvents}
		}
	}
	return nil
}

// appEventDebounce is the quiet period of an app trigger: its own, or the default that merges a burst into one run.
func appEventDebounce(declared time.Duration) time.Duration {
	if declared > 0 {
		return declared
	}
	return defaultAppEventDebounce
}

// filesEventName is the event one files.changed trigger emits. It names the job, the trigger's position and what the
// trigger watches, so an event reaches only the job that declared it, and never a trigger that replaced it with other
// folders or filters. The same configuration keeps its name, so a periodic sync keeps the job's schedule.
func filesEventName(jobID string, index int, roots []string, trigger api.Trigger) string {
	watched := sha256.Sum256(fmt.Appendf(nil, "%q|%+v", roots, trigger))
	return "files.changed:" + jobID + ":" + strconv.Itoa(index) + ":" + hex.EncodeToString(watched[:8])
}

func eventTrigger(name string, debounce time.Duration) jobs.Trigger {
	return jobs.Trigger{Kind: jobs.TriggerEvent, Event: name, Debounce: debounce}
}

func millis(value int64) time.Duration {
	return time.Duration(value) * time.Millisecond
}

// expandRoots expands a leading "~" and keeps the absolute roots, cleaned.
func expandRoots(roots []string, home string) []string {
	var expanded []string
	for _, root := range roots {
		if root == "~" || strings.HasPrefix(root, "~/") {
			root = filepath.Join(home, root[1:])
		}
		if filepath.IsAbs(root) {
			expanded = append(expanded, filepath.Clean(root))
		}
	}
	return expanded
}

// scheduleTrigger maps a declared schedule onto the scheduler's wall-clock trigger. It reports false for a time or a
// day the API refuses.
func scheduleTrigger(trigger api.Trigger) (jobs.Trigger, *fileWatch, bool) {
	minutes, err := api.ParseClockTime(trigger.At)
	if err != nil {
		return jobs.Trigger{}, nil, false
	}
	var days []time.Weekday
	for _, name := range trigger.Days {
		day, ok := api.WeekdayOf(name)
		if !ok {
			return jobs.Trigger{}, nil, false
		}
		days = append(days, day)
	}
	return jobs.Trigger{Kind: jobs.TriggerSchedule, At: time.Duration(minutes) * time.Minute, Days: jobs.OnDays(days...)}, nil, true
}
