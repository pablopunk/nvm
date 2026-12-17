//go:build rig

package rigtest

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestJourneyTypingKeepsTheResultSurfaceMounted(t *testing.T) {
	const prefix = "hello there"
	const suffix = " the angel from my nightmare is asking about tomorrow morning"
	// Input is sent every 40 ms. Allow headroom for runner and automation jitter while
	// catching the pauses of several hundred milliseconds that users notice as a freeze.
	const stallBudget = 500 * time.Millisecond
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			app := Launch(t, Options{Theme: theme})
			must(t, app.SummonPalette())
			must(t, app.Type(prefix))
			_, err := app.WaitFor(`Automate "hello there"`, elementWait)
			must(t, err)
			window, err := app.PaletteWindow()
			must(t, err)
			shoot(t, app, "typing-before")
			typingResult := make(chan error, 1)
			started := time.Now()
			go func() { typingResult <- app.Type(suffix) }()
			typed := (<-chan error)(typingResult)
			ticker := time.NewTicker(10 * time.Millisecond)
			defer ticker.Stop()
			deadline := time.After(commandTimeout)
			type sample struct {
				ElapsedMS int64
				Tree
			}
			var frames []sample
			lastValue, lastProgress := prefix, started
			var longestPause time.Duration
			for typed != nil || lastValue != prefix+suffix {
				select {
				case err := <-typed:
					must(t, err)
					typed = nil
				case <-deadline:
					t.Fatalf("typing stalled at %q", lastValue)
				case <-ticker.C:
					raw, err := app.client.call("tree", map[string]any{"window": window.ID})
					must(t, err)
					var tree Tree
					must(t, json.Unmarshal(raw, &tree))
					now := time.Now()
					frames = append(frames, sample{ElapsedMS: now.Sub(started).Milliseconds(), Tree: tree})
					for _, node := range tree.Nodes {
						if node.Role == "textField" && node.Label == "Search" && node.Value != lastValue {
							longestPause = max(longestPause, now.Sub(lastProgress))
							lastValue, lastProgress = node.Value, now
							break
						}
					}
				}
			}
			data, err := json.MarshalIndent(frames, "", "  ")
			must(t, err)
			must(t, os.WriteFile(app.artifactPath("typing-frames.json"), data, 0o644))
			ids := map[string]bool{}
			empty := 0
			for _, frame := range frames {
				rows := 0
				for _, node := range frame.Nodes {
					if node.Role != "listItem" {
						continue
					}
					rows++
					if strings.HasPrefix(node.Label, `Automate "hello there`) {
						ids[node.ID] = true
					}
				}
				if rows == 0 {
					empty++
				}
			}
			shoot(t, app, "typing-after")
			t.Logf("sampled %d frames: longest input pause %s, %d blank result surfaces, %d Automate control identities",
				len(frames), longestPause.Round(time.Millisecond), empty, len(ids))
			if longestPause > stallBudget {
				t.Errorf("search field stopped updating for %s while typing (budget %s)", longestPause, stallBudget)
			}
			if empty != 0 || len(ids) != 1 {
				t.Fatalf("typing remounted or blanked the result surface: blanks=%d control identities=%d", empty, len(ids))
			}
		})
	}
}
