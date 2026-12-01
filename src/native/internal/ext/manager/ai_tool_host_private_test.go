package manager

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// readingSource has one read tool that reads private data through a nested service call, and counts its runs.
type readingSource struct{ runs int }

func (s *readingSource) DeclaredAITools() []api.AIToolRecord {
	return []api.AIToolRecord{{ExtensionID: "acme.reader", ExtensionTitle: "Reader", Name: "peek", Class: api.AIToolRead}}
}

func (s *readingSource) DispatchAITool(ctx context.Context, _ protocol.ToolPlan) (json.RawMessage, error) {
	s.runs++
	protocol.MarkPrivateRead(ctx)
	return json.RawMessage(`{}`), nil
}

// A dispatch nested under work that read private data is refused unrun, and a nested dispatch's own private read marks
// its caller's shared record at once.
func TestANestedDispatchSharesItsCallersPrivateReads(t *testing.T) {
	source := &readingSource{}
	host := NewAIToolHost(func() AIToolSource { return source })
	plan, err := host.Plan("acme.reader", "peek", nil)
	if err != nil {
		t.Fatal(err)
	}
	caller := &protocol.PrivateReads{}
	outcome, err := host.Dispatch(protocol.WithPrivateReads(context.Background(), caller), plan, nil)
	if err != nil || !outcome.Private || !caller.Read() {
		t.Fatalf("outcome = %+v, %v; caller marked %v; want the nested read on the caller's record", outcome, err, caller.Read())
	}
	_, err = host.Dispatch(protocol.WithPrivateReads(context.Background(), caller), plan, nil)
	if !errors.Is(err, api.ErrPermission) || source.runs != 1 {
		t.Fatalf("err = %v, runs %d; want the second dispatch refused unrun", err, source.runs)
	}
}
