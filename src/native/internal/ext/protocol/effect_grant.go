package protocol

import (
	"fmt"
	"sync/atomic"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// EffectBinding is exactly what one approved effect may do; see ToolPlan.EffectBinding.
type EffectBinding struct {
	ExtensionID string
	Revision    string
	Generation  uint64
	Tool        string
	Args        string
	Class       api.AIToolClass
}

// EffectGrant is the host's one-shot token for one effect the user allowed, such as an external, destructive or setting
// tool call or a sensitive read. The host mints it when the user answers, and the dispatch of the bound call redeems it once. It never
// crosses to an extension, and it allows nothing else: a nested confirmation of the running tool, a second call or the
// same call again asks the user on its own.
type EffectGrant struct {
	binding  EffectBinding
	redeemed atomic.Bool
}

// MintEffectGrant issues a new grant bound to binding. Each grant is its own value that only the host holds, so no grant
// can stand for another.
func MintEffectGrant(binding EffectBinding) *EffectGrant {
	return &EffectGrant{binding: binding}
}

// Redeem spends the grant on the call it is bound to. It refuses a missing grant, one already spent, and one bound to
// another extension, revision, load, tool, arguments or class, and then nothing runs.
func (g *EffectGrant) Redeem(call EffectBinding) error {
	switch {
	case g == nil:
		return fmt.Errorf("this call needs the user's approval and has none: %w", api.ErrPermission)
	case g.binding != call:
		return fmt.Errorf("the user's approval was for another call: %w", api.ErrPermission)
	case !g.redeemed.CompareAndSwap(false, true):
		return fmt.Errorf("the user's approval was already used; each approval runs one call: %w", api.ErrPermission)
	}
	return nil
}

// CanonicalJSON is value with its object keys sorted, its spacing removed and its HTML characters unescaped, so two
// spellings of one value are one string and a person reads what the value holds. A value that is not JSON comes back as
// it is.
func CanonicalJSON(value []byte) string {
	decoded, ok := decodeJSONKeepingNumbers(value)
	if !ok {
		return string(value)
	}
	return encodeJSONForPeople(decoded)
}
