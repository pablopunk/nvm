package audiomute

import (
	"errors"
	"maps"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// memoryJournal keeps a copy of the pending output states.
type memoryJournal struct {
	entries map[string]bool
	saveErr error
}

func (j *memoryJournal) Save(entries map[string]bool) error {
	if j.saveErr != nil {
		return j.saveErr
	}
	j.entries = maps.Clone(entries)
	return nil
}

func (j *memoryJournal) Load() (map[string]bool, error) {
	return maps.Clone(j.entries), nil
}

func TestBeginMutesAndRestoreGivesBackThePreviousState(t *testing.T) {
	output := fake.NewOutputMute()
	journal := &memoryJournal{}
	lease, err := New(output, journal).Begin()
	if err != nil || lease == nil {
		t.Fatalf("Begin = %v, %v; want a lease", lease, err)
	}
	if state, _ := output.MuteState(); !state.WasMuted {
		t.Fatalf("output not muted after Begin")
	}
	if err := lease.Restore(); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if state, _ := output.MuteState(); state.WasMuted {
		t.Fatalf("output still muted after Restore")
	}
	if len(journal.entries) != 0 {
		t.Fatalf("journal kept an entry after a clean restore")
	}
}

func TestAnOutputThatWasAlreadyMutedStaysMuted(t *testing.T) {
	output := fake.NewOutputMute()
	output.SetState(true)
	lease, _ := New(output, &memoryJournal{}).Begin()
	_ = lease.Restore()
	if state, _ := output.MuteState(); !state.WasMuted {
		t.Fatalf("a mute the user had set was lifted by the restore")
	}
}

func TestRestoreIsIdempotentAndSafeOnANilLease(t *testing.T) {
	output := fake.NewOutputMute()
	lease, _ := New(output, &memoryJournal{}).Begin()
	_ = lease.Restore()
	_ = lease.Restore()
	if changes := output.Changes(); len(changes) != 2 {
		t.Fatalf("changes = %v, want one mute and one restore", changes)
	}
	var none *Lease
	if err := none.Restore(); err != nil {
		t.Fatalf("Restore of a nil lease = %v", err)
	}
}

func TestAnOSThatCannotMuteGetsNoLeaseAndNoError(t *testing.T) {
	output := fake.NewOutputMute()
	output.FailNext("output.muted", platform.ErrUnsupported)
	lease, err := New(output, &memoryJournal{}).Begin()
	if lease != nil || err != nil {
		t.Fatalf("Begin = %v, %v; want no lease and no error", lease, err)
	}
}

func TestAJournalThatCannotBeWrittenStopsTheMute(t *testing.T) {
	output := fake.NewOutputMute()
	journal := &memoryJournal{saveErr: errors.New("read only")}
	if _, err := New(output, journal).Begin(); err == nil {
		t.Fatalf("Begin with a journal that cannot be written succeeded")
	}
	if len(output.Changes()) != 0 {
		t.Fatalf("the output was muted without a journal entry: %v", output.Changes())
	}
}

func TestACrashLeavesAJournalThatTheNextStartGivesBack(t *testing.T) {
	output := fake.NewOutputMute()
	journal := &memoryJournal{}
	if _, err := New(output, journal).Begin(); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	// The app stops here; a new muter starts with the same journal and a muted output.
	if err := New(output, journal).RecoverAfterCrash(); err != nil {
		t.Fatalf("RecoverAfterCrash: %v", err)
	}
	if state, _ := output.MuteState(); state.WasMuted {
		t.Fatalf("output still muted after recovery")
	}
	if err := New(output, journal).RecoverAfterCrash(); err != nil || len(output.Changes()) != 2 {
		t.Fatalf("a second recovery changed the output again: %v", output.Changes())
	}
}

type routedOutput struct {
	current string
	states  map[string]bool
}

func (o *routedOutput) MuteState() (platform.OutputMuteState, error) {
	return platform.OutputMuteState{Target: o.current, WasMuted: o.states[o.current]}, nil
}

func (o *routedOutput) SetMuted(target string, muted bool) error {
	if _, connected := o.states[target]; !connected {
		return errors.New("output disconnected")
	}
	o.states[target] = muted
	return nil
}

func TestDisconnectedOutputKeepsItsOriginalStateAcrossDictations(t *testing.T) {
	output := &routedOutput{current: "headphones", states: map[string]bool{"headphones": false, "speakers": false}}
	journal := &memoryJournal{}
	muter := New(output, journal)
	lease, err := muter.Begin()
	if err != nil {
		t.Fatal(err)
	}
	delete(output.states, "headphones")
	if err := lease.Restore(); err == nil {
		t.Fatal("restoring disconnected headphones succeeded")
	}
	output.current = "speakers"
	lease, err = muter.Begin()
	if lease == nil || err == nil || !output.states["speakers"] {
		t.Fatalf("Begin on speakers = %v, %v, states %v", lease, err, output.states)
	}
	output.states["headphones"] = true
	output.current = "headphones"
	if err := lease.Refresh(); err != nil {
		t.Fatal(err)
	}
	if err := lease.Restore(); err != nil {
		t.Fatal(err)
	}
	if output.states["headphones"] || output.states["speakers"] || len(journal.entries) != 0 {
		t.Fatalf("restore left output states %v, journal %v", output.states, journal.entries)
	}
}

func TestRefreshMutesANewDefaultAndRestoresBoth(t *testing.T) {
	output := &routedOutput{current: "speakers", states: map[string]bool{"speakers": false, "headphones": false}}
	muter := New(output, &memoryJournal{})
	lease, err := muter.Begin()
	if err != nil {
		t.Fatal(err)
	}
	output.current = "headphones"
	if err := lease.Refresh(); err != nil || !output.states["headphones"] {
		t.Fatalf("Refresh = %v, output states %v", err, output.states)
	}
	if err := lease.Restore(); err != nil || output.states["speakers"] || output.states["headphones"] {
		t.Fatalf("Restore = %v, output states %v", err, output.states)
	}
}

func TestFailedRestoreDoesNotTurnAnAppMuteIntoTheOriginalState(t *testing.T) {
	output := fake.NewOutputMute()
	journal := &memoryJournal{}
	muter := New(output, journal)
	lease, err := muter.Begin()
	if err != nil {
		t.Fatal(err)
	}
	output.FailNext("output.set", errors.New("temporary failure"))
	if err := lease.Restore(); err == nil {
		t.Fatal("Restore succeeded despite the injected failure")
	}
	lease, err = muter.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.Restore(); err != nil {
		t.Fatal(err)
	}
	if state, _ := output.MuteState(); state.WasMuted {
		t.Fatal("second dictation preserved the first dictation's temporary mute")
	}
}

type timedOutMute struct {
	*fake.OutputMute
}

func (o timedOutMute) SetMuted(target string, muted bool) error {
	if err := o.OutputMute.SetMuted(target, muted); err != nil {
		return err
	}
	if muted {
		return errors.New("command timed out after applying mute")
	}
	return nil
}

func TestMuteFailureAfterTheOutputChangedRollsBack(t *testing.T) {
	output := timedOutMute{OutputMute: fake.NewOutputMute()}
	journal := &memoryJournal{}
	lease, err := New(output, journal).Begin()
	if lease != nil || err == nil {
		t.Fatalf("Begin = %v, %v, want the mute failure", lease, err)
	}
	if state, _ := output.MuteState(); state.WasMuted || len(journal.entries) != 0 {
		t.Fatalf("rollback left the output at %+v with journal %v", state, journal.entries)
	}
}
