package extview

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// submit runs an action with a full invocation, such as a form's or an editor's submit, and applies its result like any
// other action. afterRun, when set, sees whether the run failed before the result is applied.
func (s *Session) submit(h search.Host, in api.Invocation, afterRun func(failed bool)) {
	s.submitWithTypedText(h, in, afterRun, "")
}

// submitWithTypedText is submit for a composer message: while the result is applied, typed is the text the user typed
// into the composer, or empty when the message was not typed whole, and the one chat send that carries exactly that
// text may hand it to the launch grant.
func (s *Session) submitWithTypedText(h search.Host, in api.Invocation, afterRun func(failed bool), typed string) {
	if s.deps.Invoke == nil {
		h.Toast(unavailableMessage)
		return
	}
	s.deps.Invoke(s.extID, in, func(result api.Result, failure *api.Failure) {
		if result.DataChanged {
			s.revalidateMutation()
		}
		if afterRun != nil {
			afterRun(failure != nil)
		}
		s.typedComposerText = typed
		defer func() { s.typedComposerText = "" }()
		s.finish(h, s.extID, "", result, failure)
	})
}
