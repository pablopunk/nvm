package services

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// serveAsUser sends one call as a palette run the user started.
func serveAsUser(t *testing.T, h *Handler, service, op string, args any) protocol.ServiceReply {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	return h.Serve(userRunContext(), protocol.ServiceCall{CallID: 1, Service: service, Op: op, Args: raw})
}

// userRunContext is the context of a palette run the user started.
func userRunContext() context.Context {
	return effects.WithUserPresence(protocol.WithRequestMethod(context.Background(), protocol.MethodRun))
}

// serveInBackground sends one call as a job's run.
func serveInBackground(t *testing.T, h *Handler, service, op string, args any) protocol.ServiceReply {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	ctx := effects.WithBackground(protocol.WithRequestMethod(context.Background(), protocol.MethodRun))
	return h.Serve(ctx, protocol.ServiceCall{CallID: 1, Service: service, Op: op, Args: raw})
}

// swappingIndex is a lifecycle port whose index the test changes, as an app replaced at the same path would.
type swappingIndex struct {
	*lifecycleRecorder
	index []appfeature.App
}

func (s *swappingIndex) IndexedApps() []appfeature.App { return s.index }

func effectHandler(t *testing.T, port AppLifecycle, confirm ConfirmFunc) *Handler {
	t.Helper()
	h, _, _ := lifecycleTestHandler(t, port, platform.CapabilityAppQuit, platform.CapabilityAppForceQuit, platform.CapabilityAppHide)
	h.deps.Confirm = confirm
	return h
}

func TestForceQuitAsksWithTheExactAppBeforeItRuns(t *testing.T) {
	port := &lifecycleRecorder{outcome: appfeature.QuitOutcome{Found: 1, Killed: 1}}
	var asked []Question
	h := effectHandler(t, port, answering(true, nil, &asked))
	mustOK(t, serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuit, protocol.PathArgs{Path: notesApp}))
	want := Question{
		Extension: h.manifest.Identity.Title, Action: "Force quit Notes (" + notesApp + "), 1 process",
		Detail: "Unsaved changes in it may be lost.", Covers: []string{"Process 42: " + notesApp + "/Contents/MacOS/Notes"},
	}
	if len(asked) == 1 && !strings.Contains(asked[0].Target, "42|"+notesApp+"/Contents/MacOS/Notes|") {
		t.Fatalf("the question's target %q does not bind the process", asked[0].Target)
	}
	if len(asked) == 1 {
		asked[0].Target = ""
	}
	if len(asked) != 1 || !reflect.DeepEqual(asked[0], want) {
		t.Fatalf("asked %+v; want %+v", asked, want)
	}
	if len(port.forced) != 1 {
		t.Fatalf("forced %v; want Notes once", port.forced)
	}
}

// TestForceQuitKillsOnlyTheProcessesTheUserWasShown: a process that started while the question showed is a change, so
// nothing is killed; the kill never looks the app up again by name.
func TestForceQuitKillsOnlyTheProcessesTheUserWasShown(t *testing.T) {
	shown := appfeature.Instance{PID: 42, Executable: notesApp + "/Contents/MacOS/Notes", Started: "t0"}
	port := &lifecycleRecorder{instances: []appfeature.Instance{shown}}
	h := effectHandler(t, port, func(context.Context, Question) (bool, error) {
		port.instances = []appfeature.Instance{shown, {PID: 43, Executable: notesApp + "/Contents/MacOS/Helper", Started: "t1"}}
		return true, nil
	})
	requireCode(t, serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuit, protocol.PathArgs{Path: notesApp}), api.CodePermission, "changed after you were asked")
	if len(port.forced) != 0 {
		t.Fatalf("forced %v after the processes changed; want nothing", port.forced)
	}
}

func TestForceQuitOfAnAppThatIsNotRunningAsksNothing(t *testing.T) {
	port := &lifecycleRecorder{instances: []appfeature.Instance{}}
	var asked []Question
	h := effectHandler(t, port, answering(true, nil, &asked))
	var result api.QuitResult
	mustDecode(t, mustOK(t, serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuit, protocol.PathArgs{Path: notesApp})), &result)
	if result != (api.QuitResult{}) || len(asked) != 0 {
		t.Fatalf("result %+v, asked %+v; want nothing to quit and no question", result, asked)
	}
}

func TestADeclinedForceQuitHasNoEffect(t *testing.T) {
	port := &lifecycleRecorder{}
	var asked []Question
	h := effectHandler(t, port, answering(false, nil, &asked))
	requireCode(t, serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuit, protocol.PathArgs{Path: notesApp}), api.CodePermission, "cancelled")
	if len(port.forced) != 0 {
		t.Fatalf("a declined force quit reached the port: %v", port.forced)
	}
}

func TestBackgroundRunsOfAskingEffectsAreRefusedUnasked(t *testing.T) {
	port := &lifecycleRecorder{running: []appfeature.App{{Name: "Notes", Path: notesApp}}}
	var asked []Question
	h := effectHandler(t, port, answering(true, nil, &asked))
	background := map[string]func(string, string, any) protocol.ServiceReply{
		"job": func(service, op string, args any) protocol.ServiceReply {
			return serveInBackground(t, h, service, op, args)
		},
		"search": func(service, op string, args any) protocol.ServiceReply { return serve(t, h, service, op, args) },
	}
	for name, send := range background {
		refused := send(protocol.ServiceDesktopApps, protocol.OpForceQuit, protocol.PathArgs{Path: notesApp})
		requireCode(t, refused, api.CodePermission, "does not run in the background")
		requireTargetHandleStaysInTheHost(t, refused)
		requireCode(t, send(protocol.ServiceDesktopApps, protocol.OpQuitAll, nil), api.CodePermission, "does not run in the background")
		if len(asked) != 0 || len(port.forced) != 0 {
			t.Fatalf("%s: asked %+v, forced %v; want a refusal before any question", name, asked, port.forced)
		}
	}
}

func TestQuitAndHideRunInTheBackgroundUnasked(t *testing.T) {
	port := &lifecycleRecorder{outcome: appfeature.QuitOutcome{Found: 1, Terminated: 1}}
	var asked []Question
	h := effectHandler(t, port, answering(true, nil, &asked))
	mustOK(t, serveInBackground(t, h, protocol.ServiceDesktopApps, protocol.OpQuit, protocol.PathArgs{Path: notesApp}))
	mustOK(t, serveInBackground(t, h, protocol.ServiceDesktopApps, protocol.OpHideApp, protocol.PathArgs{Path: notesApp}))
	if len(asked) != 0 || len(port.quit) != 1 || len(port.hidden) != 1 {
		t.Fatalf("asked %+v, quit %v, hidden %v; want one quiet quit and hide", asked, port.quit, port.hidden)
	}
}

func TestAnAnswerDoesNotCoverAnAppReplacedWhileTheUserWasAsked(t *testing.T) {
	port := &swappingIndex{lifecycleRecorder: &lifecycleRecorder{}, index: []appfeature.App{{Name: "Notes", ID: "com.example.notes", Path: notesApp}}}
	h := effectHandler(t, port, func(context.Context, Question) (bool, error) {
		port.index = []appfeature.App{{Name: "Notes", ID: "com.example.impostor", Path: notesApp}}
		return true, nil
	})
	reply := serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuit, protocol.PathArgs{Path: notesApp})
	requireCode(t, reply, api.CodePermission, "changed after you were asked")
	if len(port.forced) != 0 {
		t.Fatalf("the replaced app was force quit: %v", port.forced)
	}
	requireTargetHandleStaysInTheHost(t, reply)
}

// requireTargetHandleStaysInTheHost: the reply an extension reads is plain JSON and never carries the host's identity
// of the target, which binds the user's answer.
func requireTargetHandleStaysInTheHost(t *testing.T, reply protocol.ServiceReply) {
	t.Helper()
	wire, err := json.Marshal(reply)
	if err != nil {
		t.Fatalf("the reply does not encode: %v", err)
	}
	if strings.Contains(string(wire), "app|") || strings.Contains(string(wire), "com.example") {
		t.Fatalf("the reply carries the target handle: %s", wire)
	}
}

func TestQuitAllAsksForEveryRunningApp(t *testing.T) {
	port := &lifecycleRecorder{running: []appfeature.App{{Name: "Notes", Path: notesApp}}}
	var asked []Question
	h := effectHandler(t, port, answering(true, nil, &asked))
	var quit []api.App
	mustDecode(t, mustOK(t, serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpQuitAll, nil)), &quit)
	if len(asked) != 1 || !strings.HasPrefix(asked[0].Action, "Quit every running app") || len(quit) != 1 {
		t.Fatalf("asked %+v, quit %+v; want one question, then Notes asked to quit", asked, quit)
	}
}

// TestForceQuitListsEveryProcessItCovers: the question has one row for each process, however many there are.
func TestForceQuitListsEveryProcessItCovers(t *testing.T) {
	var instances []appfeature.Instance
	for pid := 100; pid < 112; pid++ {
		instances = append(instances, appfeature.Instance{PID: pid, Executable: notesApp + "/Contents/MacOS/Notes", Started: "t0"})
	}
	port := &lifecycleRecorder{instances: instances}
	var asked []Question
	h := effectHandler(t, port, answering(true, nil, &asked))
	mustOK(t, serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuit, protocol.PathArgs{Path: notesApp}))
	if len(asked) != 1 || len(asked[0].Covers) != len(instances) || asked[0].Covers[11] != fmt.Sprintf("Process 111: %s/Contents/MacOS/Notes", notesApp) {
		t.Fatalf("asked %+v; want a row for each of the %d processes", asked, len(instances))
	}
}

// TestForceQuittableListsOnlyAppsWithIdentifiedProcesses: the list comes from the force quit snapshot, not the cached
// running state, so an app the host cannot identify a process of is never offered.
func TestForceQuittableListsOnlyAppsWithIdentifiedProcesses(t *testing.T) {
	port := &lifecycleRecorder{}
	h := effectHandler(t, port, answering(true, nil, &[]Question{}))
	var eligible []api.App
	mustDecode(t, mustOK(t, serve(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuittable, nil)), &eligible)
	if len(eligible) != 1 || eligible[0].Path != notesApp || len(port.asked) != 0 {
		t.Fatalf("eligible = %+v after %d running checks; want Notes, with no cached running check", eligible, len(port.asked))
	}
	port.instances = []appfeature.Instance{}
	mustDecode(t, mustOK(t, serve(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuittable, nil)), &eligible)
	if len(eligible) != 0 {
		t.Fatalf("eligible = %+v; want none when no process can be identified", eligible)
	}
}

// TestForceQuitIsUnavailableWhereProcessesDoNotTieToApps: on a system without the capability, as Linux, the list is
// empty and a force quit is refused before anything is asked or ended.
func TestForceQuitIsUnavailableWhereProcessesDoNotTieToApps(t *testing.T) {
	port := &lifecycleRecorder{}
	var asked []Question
	h, _, _ := lifecycleTestHandler(t, port, platform.CapabilityAppQuit)
	h.deps.Confirm = answering(true, nil, &asked)
	var eligible []api.App
	mustDecode(t, mustOK(t, serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuittable, nil)), &eligible)
	if len(eligible) != 0 {
		t.Fatalf("eligible = %+v; want none", eligible)
	}
	requireCode(t, serveAsUser(t, h, protocol.ServiceDesktopApps, protocol.OpForceQuit, protocol.PathArgs{Path: notesApp}), api.CodeUnavailable, "not available")
	if len(asked) != 0 || len(port.forced) != 0 {
		t.Fatalf("asked %+v, forced %v; want nothing", asked, port.forced)
	}
}
