package backend

import "testing"

// Only the provider's empty response gets its own code; other error frames keep the kind and code they had.
func TestOnlyTheProvidersEmptyResponseGetsItsCode(t *testing.T) {
	empty := streamError(envelope{Message: "Provider returned an empty response"})
	if empty.Kind != KindServer || empty.Code != CodeProviderEmptyResponse {
		t.Fatalf("empty response = %+v, want a server failure with %s", empty, CodeProviderEmptyResponse)
	}
	for _, env := range []envelope{{Message: "Internal server error"}, {Type: "ai_disabled", Message: "an empty response"}} {
		if got := streamError(env); got.Code == CodeProviderEmptyResponse {
			t.Fatalf("%+v got the empty-response code", env)
		}
	}
}
