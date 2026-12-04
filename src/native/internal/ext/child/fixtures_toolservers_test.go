package child

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

func TestToolServersFixtureListsEveryStatusWithTheSecretEntryAction(t *testing.T) {
	result := runFixtureCommand(t, "acme.toolservers", "servers")
	if result.View == nil || result.View.Kind != api.ViewList || len(result.View.Items) != 6 {
		t.Fatalf("view = %+v; want a list of six servers", result.View)
	}
	if err := result.View.Validate(); err != nil {
		t.Fatalf("the list does not validate: %v", err)
	}
	github := result.View.Items[3]
	if github.Primary == nil || github.Primary.Kind != api.ActionToolServerCredential || github.Primary.Credential == nil ||
		github.Primary.Credential.Server != "github" || github.Primary.Credential.Name != "token" {
		t.Fatalf("needs-credential row primary = %+v; want the secret-entry action for github's token", github.Primary)
	}
	if github.Primary.Text != "" || github.Primary.Ref != nil {
		t.Fatalf("the secret-entry action carries a value or a handler: %+v", github.Primary)
	}
}

func TestToolServersFixtureEmptyListOffersTheSetupRows(t *testing.T) {
	result := runFixtureCommand(t, "acme.toolservers", "empty")
	if result.View == nil || len(result.View.Items) != 3 || result.View.Items[0].Title != "Add MCP Server" {
		t.Fatalf("view = %+v; want the add, paste and import rows", result.View)
	}
}

func TestToolServersFixtureToolsLoadAfterPaintWithHintBadges(t *testing.T) {
	result := runFixtureCommand(t, "acme.toolservers", "tools")
	if result.View == nil || result.View.Source == nil || result.View.EmptyView == nil {
		t.Fatalf("view = %+v; want a source-backed list with an empty state", result.View)
	}
	_, responses := exchange(t, "acme.toolservers", protocol.Request{ID: 1, Method: protocol.MethodLoad, Invocation: &api.Invocation{Ref: api.ActionRef{ID: result.View.Source.Loader}}})
	if len(responses) != 1 || responses[0].Failure != nil {
		t.Fatalf("load responses = %+v; want one success", responses)
	}
	var items []api.Item
	if err := json.Unmarshal(responses[0].Data, &items); err != nil {
		t.Fatalf("decode items: %v", err)
	}
	if len(items) != 3 || len(items[2].Accessories) != 1 || items[2].Accessories[0].Text != "Destructive" {
		t.Fatalf("tools = %+v; want three tools, the last marked Destructive", items)
	}
}

func TestToolServersFixtureGrantsOfferAConfirmedRevoke(t *testing.T) {
	result := runFixtureCommand(t, "acme.toolservers", "grants")
	if result.View == nil || len(result.View.Items) != 1 {
		t.Fatalf("view = %+v; want one grant", result.View)
	}
	revoke := result.View.Items[0].Primary
	if revoke == nil || revoke.Confirm == nil || !revoke.Confirm.Destructive {
		t.Fatalf("revoke = %+v; want a confirmed destructive action", revoke)
	}
}

func TestToolServerCredentialActionRoundTripsWithoutAValue(t *testing.T) {
	action := api.SetToolServerCredential("Set Credential token", "github", "plan-1", api.ToolServerCredentialSecret, "token")
	encoded, err := json.Marshal(action)
	if err != nil {
		t.Fatal(err)
	}
	var decoded api.Action
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Credential == nil || *decoded.Credential != *action.Credential || decoded.Validate() != nil {
		t.Fatalf("decoded = %+v from %s", decoded, encoded)
	}
	bad := api.SetToolServerCredential("Set", "github", "plan-1", "literal", "token")
	if bad.Validate() == nil {
		t.Fatal("a credential action of an unknown kind validated")
	}
}

func TestToolServersFixtureShowsEverySignInStateWithTheHostOwnedSignIn(t *testing.T) {
	result := runFixtureCommand(t, "acme.toolservers", "sign-in")
	if result.View == nil || len(result.View.Items) != 3 {
		t.Fatalf("view = %+v; want three remote servers", result.View)
	}
	if err := result.View.Validate(); err != nil {
		t.Fatalf("the list does not validate: %v", err)
	}
	needs := result.View.Items[0]
	if needs.Accessories[0].Text != "Needs sign-in" || needs.Primary == nil || needs.Primary.Kind != api.ActionToolServerCredential ||
		needs.Primary.Credential == nil || needs.Primary.Credential.Kind != api.ToolServerCredentialOAuth || needs.Primary.Ref != nil {
		t.Fatalf("needs-sign-in row = %+v; want the host-owned sign-in as its primary", needs)
	}
	if result.View.Items[1].Accessories[0].Text != "Signing in" {
		t.Fatalf("second row = %+v; want signing in", result.View.Items[1])
	}
	signedIn := result.View.Items[2]
	titles := []string{}
	for _, action := range signedIn.Actions {
		titles = append(titles, action.Title)
	}
	if signedIn.Accessories[0].Text != "Ready" || !slices.Contains(titles, "Sign Out") || !slices.Contains(titles, "Sign In Again") {
		t.Fatalf("signed-in row = %+v (actions %v)", signedIn, titles)
	}
}

func TestToolServerSignInActionsRoundTripWithoutAToken(t *testing.T) {
	for _, action := range []api.Action{
		api.SignInToolServer("Sign In", "linear", "plan-1"), api.SetToolServerClientID("Set OAuth Client ID", "linear", "plan-1"),
	} {
		encoded, err := json.Marshal(action)
		if err != nil {
			t.Fatal(err)
		}
		var decoded api.Action
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.Credential == nil || *decoded.Credential != *action.Credential || decoded.Validate() != nil || decoded.Text != "" {
			t.Fatalf("decoded = %+v from %s", decoded, encoded)
		}
	}
}
