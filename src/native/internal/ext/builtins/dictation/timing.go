package dictation

import (
	"strconv"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/dictation/cleanup"
)

// stopTiming measures the stages between the key press that stops a dictation and the paste, and logs them once, so
// the logs say which stage a slow dictation waited on.
type stopTiming struct {
	ctx    api.Context
	start  time.Time
	last   time.Time
	stages map[string]string
}

func startStopTiming(ctx api.Context) *stopTiming {
	now := ctx.Clock().Now()
	return &stopTiming{ctx: ctx, start: now, last: now, stages: map[string]string{}}
}

// mark ends the stage named stage, which ran since the previous mark.
func (t *stopTiming) mark(stage string) {
	now := t.ctx.Clock().Now()
	t.stages[stage+"Ms"] = strconv.FormatInt(now.Sub(t.last).Milliseconds(), 10)
	t.last = now
}

// log writes the stages, the whole wait, how the transcript was cleaned and how many words it had.
func (t *stopTiming) log(outcome cleanup.Outcome, words int) {
	t.stages["totalMs"] = strconv.FormatInt(t.ctx.Clock().Now().Sub(t.start).Milliseconds(), 10)
	t.stages["words"] = strconv.Itoa(words)
	if outcome != "" {
		t.stages["cleanup"] = string(outcome)
	}
	t.ctx.Logs().Log(api.LogInfo, "Dictation timing", t.stages)
}
