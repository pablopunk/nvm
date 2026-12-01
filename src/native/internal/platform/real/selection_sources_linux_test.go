package real

import (
	"context"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func TestX11SourceNamesTheCapturedWindowByItsClass(t *testing.T) {
	helper := fake.NewHelper()
	helper.Script("xprop", fake.HelperScript{Stdout: []byte(`WM_CLASS(STRING) = "mousepad", "Mousepad"` + "\n")})
	source, err := newSelectionSources(helper).Identify(context.Background(), platform.FocusTarget{Window: "4194307", PID: 812})
	if err != nil {
		t.Fatal(err)
	}
	want := platform.SelectionSource{AppName: "Mousepad", AppID: "mousepad", PID: 812, Window: "4194307"}
	if source != want || source.ControlKnown() {
		t.Fatalf("source = %+v; want %+v without a control", source, want)
	}
}

func TestX11SourceNeedsACapturedWindow(t *testing.T) {
	if _, err := newSelectionSources(fake.NewHelper()).Identify(context.Background(), platform.FocusTarget{}); err == nil {
		t.Fatal("a source was named without a captured window")
	}
}

func TestParseWMClassReadsInstanceAndClass(t *testing.T) {
	for line, want := range map[string][2]string{
		`WM_CLASS(STRING) = "nvm", "Nevermind"`:   {"nvm", "Nevermind"},
		`WM_CLASS:  not found.`:                   {"", ""},
		`WM_CLASS(STRING) = "a b", "A, B"` + "\n": {"a b", "A, B"},
	} {
		instance, class := parseWMClass(line)
		if instance != want[0] || class != want[1] {
			t.Errorf("parseWMClass(%q) = %q, %q", line, instance, class)
		}
	}
}
