//go:build rig

package rigtest

import (
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// A plain AI chat, opened with Tab from the root, writes an extension as a builder chat does: its first request carries
// no builder guide, the model reads the guide with read_extension_guide, writes the extension with write_extension in
// the same turn, and the extension's row shows on the root.

const (
	chatBuildsRequest  = "make me a clock in the palette"
	chatBuildsRootRow  = "Clock from a chat"
	chatBuildsDoneText = "The clock from this chat is installed."
	chatBuildsManifest = `{"apiVersion":"1.0","id":"user.clock-from-chat","title":"Clock from a chat","icon":"clock"}`
	// chatBuildsGuideMark is a line of the builder's guide that only the guide carries.
	chatBuildsGuideMark = "You write extensions for Nevermind"
	chatBuildsListQuery = "clock from"
)

func TestJourneyAPlainChatBuildsAnExtension(t *testing.T) {
	fake := StartFakeBackend(t)
	fake.SetScript(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call_guide", Name: "read_extension_guide", Arguments: []string{`{}`}}),
		fixtures.ToolCallReply("", writeCall(t, "call_write", chatBuildsManifest, clockSource(chatBuildsRootRow))),
		fixtures.TextReply(chatBuildsDoneText),
	)
	app := Launch(t, Options{Backend: fake.URL})
	signInThroughAccount(t, app, fake)
	hidePalette(t, app)

	must(t, app.SummonPalette())
	askAIFromRoot(t, app, chatBuildsRequest)
	_, err := app.WaitFor(chatBuildsDoneText, builderWait)
	must(t, err)
	shoot(t, app, "chat-builds-1-done")
	bodies := chatRequestBodies(fake)
	if len(bodies) != 3 {
		t.Fatalf("chat requests = %d, want the guide read, the write and the answer", len(bodies))
	}
	if strings.Contains(bodies[0], chatBuildsGuideMark) || !strings.Contains(bodies[1], chatBuildsGuideMark) {
		t.Fatal("the plain chat did not start without the guide and then read it")
	}
	if !strings.Contains(bodies[0], "write_extension") {
		t.Fatal("the plain chat was not offered write_extension")
	}

	hidePalette(t, app)
	must(t, app.SummonPalette())
	must(t, app.Type(chatBuildsListQuery))
	waitForRow(t, app, chatBuildsRootRow, builderWait)
	shoot(t, app, "chat-builds-2-row-on-root")
}
