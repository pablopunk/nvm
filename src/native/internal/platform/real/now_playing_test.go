package real

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestTrackLinesReadEachPlayersUnits(t *testing.T) {
	spotify, ok := parseTrackLine("Spotify\tplaying\tCan't Stop\tRHCP\tBy the Way\t12,5\t269000\thttps://i.scdn.co/x\n", time.Second, time.Millisecond)
	if !ok || !spotify.Playing || spotify.Position != 12500*time.Millisecond || spotify.Duration != 269*time.Second || spotify.Artwork != "https://i.scdn.co/x" {
		t.Fatalf("spotify = %+v, %v", spotify, ok)
	}
	mpris, ok := parseTrackLine("firefox\tpaused\tVideo\t\t\t1000000\t\t\n", time.Microsecond, time.Microsecond)
	if !ok || mpris.Playing || mpris.Position != time.Second || mpris.Duration != 0 {
		t.Fatalf("mpris = %+v, %v", mpris, ok)
	}
	for _, line := range []string{"", "Music\tstopped\tSong\ta\tb\t0\t0\t", "Music\tplaying\t\ta\tb\t0\t0\t", "too\tfew"} {
		if _, ok := parseTrackLine(line, time.Second, time.Second); ok {
			t.Errorf("parseTrackLine(%q) read a track", line)
		}
	}
}

func TestPickTrackPrefersThePlayingOne(t *testing.T) {
	paused, playing := platform.Track{Title: "a"}, platform.Track{Title: "b", Playing: true}
	if got, ok := pickTrack([]platform.Track{paused, playing}); !ok || got.Title != "b" {
		t.Fatalf("pickTrack = %+v", got)
	}
	if got, ok := pickTrack([]platform.Track{paused}); !ok || got.Title != "a" {
		t.Fatalf("pickTrack = %+v", got)
	}
	if _, ok := pickTrack(nil); ok {
		t.Fatal("pickTrack found a track in nothing")
	}
}
