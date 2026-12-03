package timing

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/diag/analytics"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
)

func TestRefusedRunIsBlockedNotFailed(t *testing.T) {
	if outcome, ok := mapRunOutcome(manager.RunOutcomeRefused); !ok || outcome != analytics.OutcomeBlocked {
		t.Fatalf("refused maps to %q %v", outcome, ok)
	}
}
