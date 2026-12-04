package toolservers

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func (f *fakeServers) SignOut(id string) error {
	f.record("sign out " + id)
	return nil
}

func actionTitles(item api.Item) []string {
	titles := []string{item.Primary.Title}
	for _, action := range item.Actions {
		titles = append(titles, action.Title)
	}
	return titles
}

// TestRemoteServersThatSignInOfferTheHostOwnedSignIn: a server that needs a sign-in signs in on Enter, through the host's
// action bound to the plan the row showed; one whose service needs a client ID asks for it first; a signed-in server
// offers Sign In Again and a confirmed Sign Out; no other server shows any of them.
func TestRemoteServersThatSignInOfferTheHostOwnedSignIn(t *testing.T) {
	view := open(t, &fakeServers{servers: []api.ToolServer{
		{ID: "needs", Transport: "http", Status: api.ToolServerNeedsSignIn, SignIn: signInNeeded, Program: "https://mcp.example.com/mcp", Plan: "p1"},
		{ID: "client", Transport: "http", Status: api.ToolServerNeedsSignIn, SignIn: signInNeeded, NeedsClientID: true, Plan: "p2"},
		{ID: "in", Transport: "http", Status: api.ToolServerIdle, SignIn: signInSignedIn, StoredSignIn: true, Plan: "p3"},
		{ID: "local", Status: api.ToolServerIdle, Plan: "p4"},
	}})
	needs, client, in, local := view.Items[0], view.Items[1], view.Items[2], view.Items[3]
	if needs.Accessories[0].Text != "Needs sign-in" || needs.Primary.Kind != api.ActionToolServerCredential ||
		needs.Primary.Credential.Kind != api.ToolServerCredentialOAuth || needs.Primary.Credential.Plan != "p1" || needs.Primary.Ref != nil {
		t.Fatalf("needs = %+v; want the host-owned sign-in bound to the plan shown", needs.Primary)
	}
	if client.Primary.Credential == nil || client.Primary.Credential.Kind != api.ToolServerCredentialOAuthClient {
		t.Fatalf("client = %+v; want the client ID prompt first", client.Primary)
	}
	if titles := actionTitles(in); !slices.Contains(titles, "Sign In Again") || !slices.Contains(titles, "Sign Out") {
		t.Fatalf("signed-in actions = %v", titles)
	}
	if titles := actionTitles(needs); slices.Contains(titles, "Sign Out") {
		t.Fatalf("a server with no stored tokens offers Sign Out: %v", titles)
	}
	refused := open(t, &fakeServers{servers: []api.ToolServer{
		{ID: "refused", Transport: "http", Status: api.ToolServerNeedsSignIn, SignIn: signInNeeded, StoredSignIn: true, Plan: "p5"},
	}}).Items[0]
	if titles := actionTitles(refused); !slices.Contains(titles, "Sign Out") {
		t.Fatalf("a server that needs a sign-in but still stores tokens lacks Sign Out: %v", titles)
	}
	for _, row := range []api.ToolServer{
		{ID: "unavailable", Transport: "http", Status: api.ToolServerUnavailable, StoredSignIn: true},
		{ID: "own-header", Transport: "http", Status: api.ToolServerIdle, StoredSignIn: true, Plan: "p6"},
	} {
		item := open(t, &fakeServers{servers: []api.ToolServer{row}}).Items[0]
		if titles := actionTitles(item); !slices.Contains(titles, "Sign Out") {
			t.Fatalf("%s stores tokens but lacks Sign Out: %v", row.ID, titles)
		}
	}
	for _, title := range actionTitles(local) {
		if title == "Sign In" || title == "Sign Out" {
			t.Fatalf("a local server offers %q", title)
		}
	}
	var signOut api.Action
	for _, action := range in.Actions {
		if action.Title == "Sign Out" {
			signOut = action
		}
	}
	if signOut.Confirm == nil {
		t.Fatalf("sign out = %+v; want a confirmation", signOut)
	}
	servers := &fakeServers{}
	run(t, servers, *signOut.Ref)
	if servers.calls[0] != "sign out in" {
		t.Fatalf("calls = %v", servers.calls)
	}
}
