package hostjobs

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/jobs"
)

// The MCP server idle sweep stops servers with no queued or active call for the idle window. It runs every minute, so
// a server stops at most a minute after its window ends.
const (
	ToolServerIdleSweepID      = "toolservers.idle-sweep"
	ToolServerIdleSweepEvery   = time.Minute
	ToolServerIdleSweepTimeout = 10 * time.Second
)

// ToolServerIdleSweep returns the job definition. stopIdle stops the idle servers and returns how many it stopped.
func ToolServerIdleSweep(stopIdle func() int) jobs.Definition {
	return jobs.Definition{
		ID:       ToolServerIdleSweepID,
		Title:    "Stop Idle MCP Servers",
		Owner:    jobs.OwnerHost,
		Scope:    "toolservers",
		Triggers: []jobs.Trigger{{Kind: jobs.TriggerInterval, Every: ToolServerIdleSweepEvery}},
		Budget:   jobs.Budget{Timeout: ToolServerIdleSweepTimeout},
		Run: func(context.Context, jobs.Run) error {
			stopIdle()
			return nil
		},
	}
}
