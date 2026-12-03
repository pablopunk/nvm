package codemode

import (
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// knownErrorCodes are the codes the model may read. An extension's failure may carry any word in its code, so any other
// code reads as internal.
var knownErrorCodes = map[api.ErrorCode]bool{
	api.CodeInternal: true, api.CodeUnavailable: true, api.CodeUnsupported: true, api.CodePermission: true,
	api.CodeInvalid: true, api.CodeNotFound: true, api.CodeQuota: true, api.CodeTimeout: true, api.CodeCancelled: true,
	api.CodeAlreadyRunning: true, api.CodeArgumentsRefused: true,
}

func modelSafeErrorCode(code api.ErrorCode) api.ErrorCode {
	if knownErrorCodes[code] {
		return code
	}
	return api.CodeInternal
}

// modelFailureOfRun is what the model reads of a call that failed when it ran: the failure as it came, or, when an
// extension's code answered the call, a reason the host wrote with the error code.
func (r rule) modelFailureOfRun(failure api.Failure) api.Failure {
	if !r.runsExtensionCode {
		return failure
	}
	code := modelSafeErrorCode(failure.Code)
	return api.Failure{Code: code, Message: fmt.Sprintf(
		"the extension tool failed (error code %s); the user sees the extension's own message", code)}
}
