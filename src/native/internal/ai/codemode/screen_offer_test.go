package codemode

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestTheIndexPointsAtReadScreenOnlyWhereItIsOffered(t *testing.T) {
	for _, offers := range []Offers{{}, {ScreenRead: true}} {
		tool := CapabilitiesTool(offers)
		_, err := tool.Run(context.Background(), json.RawMessage(`{"service":"Screen"}`))
		if err == nil || strings.Contains(err.Error(), readScreenToolName) != offers.ScreenRead {
			t.Fatalf("offers %+v: unknown service error %v", offers, err)
		}
		index, err := tool.Run(context.Background(), json.RawMessage(`{}`))
		if err != nil || strings.Contains(index.Text, readScreenToolName) != offers.ScreenRead {
			t.Fatalf("offers %+v: the whole index names read_screen = %v (%v)", offers, !offers.ScreenRead, err)
		}
	}
}
