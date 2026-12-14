package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
)

type builderTask struct {
	prompts    []string
	score      func(*builderHarness, string, bool) []taskCheck
	beforeEdit func(*builderHarness, string) bool
	release    bool
}

type taskCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
}

type taskTurn struct {
	Seconds        float64 `json:"seconds"`
	Writes         int     `json:"writes"`
	RejectedWrites int     `json:"rejectedWrites"`
	Error          string  `json:"error,omitempty"`
}

type taskResult struct {
	Task      string      `json:"task"`
	Model     string      `json:"model"`
	Tier      string      `json:"tier"`
	Extension string      `json:"extension,omitempty"`
	Turns     []taskTurn  `json:"turns"`
	Checks    []taskCheck `json:"checks"`
}

func builderTaskByID(id string) (builderTask, bool) {
	switch id {
	case "shared-bill":
		return builderTask{
			prompts: []string{
				"Build an extension that answers root search queries such as 'split 120 tax 10 tip 20 people 4'. Tax and tip are percentages of the pretax bill. Show the total and per-person amount, with labels and two decimal places. Enter copies the itemized result. Ignore unrelated queries and show an actionable error for a zero or negative number of people.",
				"Edit that same extension to accept an optional fixed-amount coupon at the end, for example 'split 120 tax 10 tip 20 people 4 coupon 20'. Subtract it before applying tax and tip. Clamp a coupon larger than the bill so the total never goes below zero. Keep the existing syntax and behavior.",
				"One final change. Split cents fairly so equal shares differ by at most one cent and add up to the total. Show both share amounts and the number of people paying each when the amounts differ. Keep the previous tax, tip, coupon, copy and validation behavior. Enter should copy the itemized result including both shares when they differ.",
			},
			score: scoreSharedBill,
		}, true
	case "reading-queue":
		return builderTask{
			prompts: []string{
				"Build a Reading Queue command backed by persistent storage. On first run seed exactly these entries: Alpine Notes at https://example.com/alpine and Brook Guide at https://example.com/brook are unread, Cedar Review at https://example.com/cedar is already read. Use a palette list with unread rows first. Enter should open the actual URL. Show a mark-read or mark-unread action on each row that updates the list and saves the state. Opening the command must preserve the state.",
				"Edit the same extension. Add a Copy Link secondary action to each row and a separate Unread Queue command that opens a list of only unread entries. Keep the original Reading Queue and any changes I already made to the data.",
				"Edit it again to add Pin and Unpin actions. Pinned articles should appear above all unpinned articles in Reading Queue, even when the pinned article is read. Start with nothing pinned. Pinning must survive a restart and leave read state alone. Keep Copy Link and the Unread Queue, which must continue to exclude read links.",
			},
			beforeEdit: markAlpineRead,
			score:      scoreReadingQueue,
		}, true
	case "release-check":
		return releaseBuilderTask(), true
	default:
		return builderTask{}, false
	}
}

func runBuilderTask(opts options, client *backend.Client, stdout io.Writer) error {
	task, _ := builderTaskByID(opts.task)
	if len(opts.tiers) != 1 {
		return fmt.Errorf("-task needs one explicit tier")
	}
	tier := opts.tiers[0]
	model, err := client.ActiveModel(context.Background(), backend.ActiveModelQuery{Role: string(tier)})
	if err != nil {
		return fmt.Errorf("resolve task model: %w", err)
	}
	harness, err := newBuilderHarnessWithRelease(client, task.release)
	if err != nil {
		return err
	}
	defer harness.close()
	record, err := harness.svc.NewChat(chat.KindConversation, tier)
	if err != nil {
		return err
	}
	if err := harness.svc.StartBuilding(record.ID); err != nil {
		return err
	}
	chatID := record.ID
	result := taskResult{Task: opts.task, Model: model.ID, Tier: string(tier)}
	marked := false
	turnLimit := 3 * time.Minute
	if task.release {
		turnLimit = builderTurnLimit
	}
	for i, prompt := range task.prompts {
		previous := len(record.Messages)
		started := time.Now()
		newRecord, turnErr := harness.askWithin(chatID, prompt, turnLimit)
		turn := taskTurn{Seconds: time.Since(started).Seconds()}
		if turnErr == nil {
			record = newRecord
			for _, message := range record.Messages[min(previous, len(record.Messages)):] {
				if message.Tool != nil && message.Author == chat.AuthorTool && message.Tool.Name == builderWriteTool {
					turn.Writes++
					if message.Status != chat.StatusComplete {
						turn.RejectedWrites++
					}
				}
			}
			if harness.outcome.Err != nil {
				turn.Error = failureOf(harness.outcome.Err).String()
			}
		} else {
			turn.Error = turnErr.Error()
		}
		result.Turns = append(result.Turns, turn)
		fmt.Fprintf(stdout, "turn %d · %.1fs · %d/%d successful writes · %s\n", i+1, turn.Seconds, turn.Writes-turn.RejectedWrites, turn.Writes, turn.Error)
		if turnErr != nil {
			break
		}
		if i == 0 && task.beforeEdit != nil {
			marked = task.beforeEdit(harness, record.Extension)
		}
	}
	result.Extension = record.Extension
	result.Checks = task.score(harness, result.Extension, marked)
	if result.Extension != "" {
		copyExtension(harness.manager, result.Extension, filepath.Join(opts.outDir, "extension"))
	}
	writeTranscript(filepath.Join(opts.outDir, "transcript.txt"), record)
	for _, check := range result.Checks {
		fmt.Fprintf(stdout, "%t\t%s\n", check.Passed, check.Name)
	}
	return writeTaskResult(filepath.Join(opts.outDir, "task.json"), result)
}

func writeTaskResult(path string, result taskResult) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
