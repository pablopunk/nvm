package services

import (
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/extai/extaitest"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

func TestAskSendsNoPromptWhenRouteLookupOutlastsItsDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rig := extaitest.New(t)
		rig.Set.HTTP.Handle(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == fixtures.ActiveModelPath {
				time.Sleep(4 * time.Second)
			}
			rig.Backend.ServeHTTP(w, r)
		}))
		handler := aiHandler(t, rig, api.CapabilityAI)
		reply := aiCall(t, handler, protocol.OpAsk, protocol.AIAskArgs{
			Prompt:  "Transcript and screen terms",
			Options: api.AIOptions{Model: api.ModelFast, DeadlineUnixMs: time.Now().Add(3 * time.Second).UnixMilli()},
		})
		if reply.Failure == nil || reply.Failure.Code != api.CodeTimeout {
			t.Errorf("failure = %+v, want a timeout", reply.Failure)
		}
		requests := rig.Set.HTTP.Requests()
		if len(requests) != 1 || !strings.Contains(requests[0].URL, fixtures.ActiveModelPath) {
			t.Errorf("backend requests = %+v, want only the route lookup", requests)
		}
	})
}
