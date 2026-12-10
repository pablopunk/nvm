package nowplaying

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestTrackCardShowsCoverProgressAndWhatAClickDoes(t *testing.T) {
	card := trackWidget(api.NowPlaying{
		Title: "Can't Stop", Artist: "Red Hot Chili Peppers", Playing: true, PositionMs: 30_000, DurationMs: 120_000,
		Artwork: "https://i.scdn.co/image/cover",
	})
	if card.Title != "Can't Stop" || card.Subtitle != "Red Hot Chili Peppers" || card.Icon != "pause" {
		t.Fatalf("card = %+v", card)
	}
	if card.Image == nil || card.Progress == nil || *card.Progress != 0.25 || card.Action == nil || card.Action.Title != "Pause" {
		t.Fatalf("card = %+v", card)
	}
	paused := trackWidget(api.NowPlaying{Title: "Song", App: "Music", Artwork: "file:///tmp/cover.png"})
	if paused.Icon != "play" || paused.Subtitle != "Playing in Music" || paused.Image != nil || paused.Progress != nil {
		t.Fatalf("paused card = %+v", paused)
	}
}
