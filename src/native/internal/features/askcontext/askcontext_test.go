package askcontext

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
)

type order struct {
	mu  sync.Mutex
	log []string
}

func (o *order) add(step string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.log = append(o.log, step)
}

func allSources(o *order) Sources {
	return Sources{
		Front:     func(context.Context) Front { o.add("front"); return Front{App: "Browser", WindowTitle: "Docs"} },
		Selection: func(context.Context) (string, error) { o.add("selection"); return "chosen words", nil },
		Picture:   func(context.Context) ([]byte, error) { o.add("picture"); return []byte("png"), nil },
		Recognize: func(context.Context, []byte) (string, error) { return "words on screen", nil },
	}
}

func TestEverySourceIsReadBeforeCaptureReturns(t *testing.T) {
	o := &order{}
	got := Capture(context.Background(), allSources(o), Want{Selection: true, Screen: true})
	o.add("chat opens")
	slices.Sort(o.log[:3])
	if want := []string{"front", "picture", "selection", "chat opens"}; !slices.Equal(o.log, want) {
		t.Fatalf("order = %v; want every read before the chat opens", o.log)
	}
	if got.Selection != "chosen words" || string(got.PNG) != "png" || got.Front.App != "Browser" || len(got.Missing) != 0 {
		t.Fatalf("captured = %+v", got)
	}
}

func TestOnlyWhatTheCommandAsksForIsRead(t *testing.T) {
	o := &order{}
	got := Capture(context.Background(), allSources(o), Want{Selection: true})
	if slices.Contains(o.log, "picture") || len(got.PNG) != 0 {
		t.Fatalf("log = %v; the screen was not asked for", o.log)
	}
}

func TestASourceTheComputerLacksIsLeftOutWithAReason(t *testing.T) {
	sources := allSources(&order{})
	sources.Selection, sources.Picture = nil, nil
	got := Capture(context.Background(), sources, Want{Selection: true, Screen: true})
	if !got.Empty() || len(got.Missing) != 2 || got.Front.App != "Browser" {
		t.Fatalf("captured = %+v; want names only and two reasons", got)
	}
}

func TestAFailedOrEmptySelectionIsReportedNotAttached(t *testing.T) {
	sources := allSources(&order{})
	sources.Selection = func(context.Context) (string, error) { return "  \n", nil }
	got := Capture(context.Background(), sources, Want{Selection: true})
	if got.Selection != "" || len(got.Missing) != 1 || got.Missing[0] != "No text is selected" {
		t.Fatalf("captured = %+v", got)
	}
	sources.Selection = func(context.Context) (string, error) { return "", errors.New("Select text in a normal field") }
	got = Capture(context.Background(), sources, Want{Selection: true})
	if len(got.Missing) != 1 || got.Missing[0] != "Select text in a normal field" {
		t.Fatalf("captured = %+v; want the worded reason", got)
	}
}

func fitTo(data []byte, mime string, err error) Fitter {
	return func([]byte) ([]byte, string, error) { return data, mime, err }
}

func TestAPictureIsAttachedAsAPictureWhereTheModelSeesPictures(t *testing.T) {
	sources := allSources(&order{})
	got := Capture(context.Background(), sources, Want{Selection: true, Screen: true})
	bundle := got.Bundle(context.Background(), sources, true, fitTo([]byte("jpg"), "image/jpeg", nil))
	if len(bundle.Pictures) != 1 || bundle.Pictures[0].MimeType != "image/jpeg" {
		t.Fatalf("bundle = %+v; want one picture", bundle)
	}
	names := []string{}
	for _, s := range bundle.Snippets {
		names = append(names, s.Name)
	}
	if !slices.Equal(names, []string{"Where: Browser — Docs", "Selected text"}) {
		t.Fatalf("snippets = %v", names)
	}
}

func TestAPictureTheModelCannotTakeFallsBackToItsText(t *testing.T) {
	sources := allSources(&order{})
	got := Capture(context.Background(), sources, Want{Screen: true})
	for name, seesPictures := range map[string]bool{"text tier": false, "picture too large": true} {
		fit := fitTo(nil, "", errors.New("too large"))
		bundle := got.Bundle(context.Background(), sources, seesPictures, fit)
		last := bundle.Snippets[len(bundle.Snippets)-1]
		if len(bundle.Pictures) != 0 || last.Name != "Text on screen" || last.Text != "words on screen" {
			t.Fatalf("%s: bundle = %+v; want the recognized text", name, bundle)
		}
	}
}

func TestNothingCapturedMakesNoAttachmentAndSaysWhy(t *testing.T) {
	sources := Sources{}
	got := Capture(context.Background(), sources, Want{Selection: true, Screen: true})
	bundle := got.Bundle(context.Background(), sources, true, nil)
	if len(bundle.Snippets) != 0 || len(bundle.Pictures) != 0 || len(bundle.Notes) != 2 {
		t.Fatalf("bundle = %+v", bundle)
	}
}
