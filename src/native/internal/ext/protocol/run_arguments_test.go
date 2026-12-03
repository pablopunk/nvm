package protocol

import (
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestArgumentsRefusedCrossesBackAsInvalidInput(t *testing.T) {
	err := ErrorOf(&api.Failure{Code: api.CodeArgumentsRefused, Message: "arguments refused: x"})
	if !errors.Is(err, api.ErrInvalidInput) || err.Error() != "arguments refused: x" {
		t.Fatalf("error %v", err)
	}
	if back := api.FailureOf(err); back.Code != api.CodeInvalid {
		t.Fatalf("a refusal that crosses back as an error must not keep the nothing-ran code: %+v", back)
	}
}
