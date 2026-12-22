package real

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func TestPulseOutputMuteUsesTheCapturedSink(t *testing.T) {
	helper := fake.NewHelper()
	helper.Script("pactl",
		fake.HelperScript{Stdout: []byte("speakers\n")},
		fake.HelperScript{Stdout: []byte(`[{"name":"headphones","mute":true},{"name":"speakers","mute":false}]`)},
		fake.HelperScript{},
		fake.HelperScript{},
	)
	output := newOutputMute(helper)
	state, err := output.MuteState()
	if err != nil || state != (platform.OutputMuteState{Target: "speakers"}) {
		t.Fatalf("MuteState = %+v, %v", state, err)
	}
	if err := output.SetMuted(state.Target, true); err != nil {
		t.Fatal(err)
	}
	if err := output.SetMuted(state.Target, state.WasMuted); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"get-default-sink"},
		{"-f", "json", "list", "sinks"},
		{"set-sink-mute", "speakers", "1"},
		{"set-sink-mute", "speakers", "0"},
	}
	calls := helper.Calls()
	if len(calls) != len(want) {
		t.Fatalf("calls = %+v, want %v", calls, want)
	}
	for i, args := range want {
		if !slices.Equal(calls[i].Args, args) {
			t.Fatalf("pactl call %d = %v, want %v", i, calls[i].Args, args)
		}
	}
}

func TestPulseOutputMuteRequiresAKnownMuteState(t *testing.T) {
	helper := fake.NewHelper()
	helper.Script("pactl",
		fake.HelperScript{Stdout: []byte("speakers\n")},
		fake.HelperScript{Stdout: []byte(`[{"name":"speakers"}]`)},
	)
	if _, err := newOutputMute(helper).MuteState(); err == nil {
		t.Fatal("MuteState accepted a missing mute status")
	}
}
