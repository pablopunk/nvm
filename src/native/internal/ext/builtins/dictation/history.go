package dictation

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/dictation/history"
)

// Copy of the history view: its title, search placeholder and empty state, as 1.x showed them.
const (
	historyPlaceholder   = "Search dictation history"
	historyEmptyTitle    = "No dictation history"
	historyEmptyHint     = "Completed dictations will appear here."
	recordingTitle       = "Unfinished dictation"
	failedRecordingTitle = "Failed dictation"
	clearTitle           = "Clear History"
	clearMessage         = "Delete all transcripts and saved recordings? This cannot be undone."
	clearLabel           = "Clear history"
	deleteRecordHint     = "Delete this saved audio? It cannot be recovered."
	deleteRecordLabel    = "Delete recording"
	deleteTextHint       = "Delete this transcript? This cannot be undone."
	deleteTextLabel      = "Delete transcript"
	timeLayout           = "2006-01-02 15:04"
	previewTitle         = "Dictation"
)

// readHistory returns the saved transcripts, newest first. Until the built-in saves its own, the app's legacy list answers.
func (e Extension) readHistory(ctx api.Context) []history.Entry {
	var saved []history.Entry
	if found, err := ctx.Storage().Get(storageHistoryKey, &saved); err == nil && found {
		return history.Clean(saved)
	}
	return history.Clean(e.legacy.History)
}

// saveTranscript adds a finished dictation to the history. A save that fails is logged, and the dictation still pastes.
func (e Extension) saveTranscript(ctx api.Context, text string) {
	if err := e.addTranscript(ctx, text); err != nil {
		ctx.Logs().Log(api.LogWarn, "Dictation history save failed", map[string]string{"message": err.Error()})
	}
}

func (e Extension) addTranscript(ctx api.Context, text string) error {
	now := ctx.Clock().Now()
	return e.addEntry(ctx, history.Entry{ID: "dictation-" + strconv.FormatInt(now.UnixNano(), 36), Text: text, CreatedAt: now.UnixMilli()})
}

// addEntry puts entry in front of the transcripts, replacing the one with its id.
func (e Extension) addEntry(ctx api.Context, entry history.Entry) error {
	return writeHistory(ctx, history.Add(history.Remove(e.readHistory(ctx), entry.ID), entry))
}

func writeHistory(ctx api.Context, entries []history.Entry) error {
	return ctx.Storage().Set(storageHistoryKey, entries)
}

// historyView is the Dictation History list: the unfinished dictations with Retry, then the transcripts with Copy and
// Delete. Transcripts past the cap drop the oldest; saved recordings are never dropped here, since their words exist
// nowhere else until a retry succeeds.
func (e Extension) historyView(ctx api.Context) api.View {
	entries, saved := e.retainedHistory(ctx)
	engine := readSettings(ctx).Engine
	items := make([]api.Item, 0, len(saved)+len(entries))
	for _, recording := range saved {
		items = append(items, recordingItem(recording, engine))
	}
	for _, entry := range entries {
		items = append(items, transcriptItem(entry))
	}
	view := api.ListView(historyTitle, items...)
	view.Subtitle = fmt.Sprintf("%d transcripts · %d saved recordings", len(entries), len(saved))
	view.Placeholder = historyPlaceholder
	view.EmptyView = &api.EmptyState{Title: historyEmptyTitle, Subtitle: historyEmptyHint}
	if len(items) > 0 {
		clearAll := clearAction()
		view.Actions = []api.Action{clearAll}
		view.ActionPanel = api.Panel(api.Section("", clearAll))
	}
	return view
}

// retainedHistory returns the transcripts and saved dictations to show. The transcripts stay within the cap, and the
// ones past it are deleted; every saved dictation is shown until it is transcribed or the user deletes it.
func (e Extension) retainedHistory(ctx api.Context) ([]history.Entry, []api.SavedDictation) {
	entries := e.readHistory(ctx)
	saved, err := ctx.Dictation().Recordings()
	if err != nil {
		saved = nil
	}
	if len(entries) <= history.MaxEntries {
		return entries, saved
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].CreatedAt > entries[j].CreatedAt })
	shown := entries[:history.MaxEntries]
	_ = writeHistory(ctx, shown)
	return shown, saved
}

// recordingItem is the row of an unfinished dictation: Enter retries it on the chosen engine, and its menu deletes the
// saved audio. With On This Device chosen, the menu also retries on the cloud, which only the user picks. A dictation
// whose transcription failed says why.
func recordingItem(recording api.SavedDictation, engine api.DictationEngine) api.Item {
	args := map[string]string{argID: recording.ID}
	retry := api.Run(refRetry, "Retry Transcription", args)
	remove := api.Destructive(api.WithConfirmation(
		api.Run(refDeleteRecording, "Delete Recording", args),
		api.Confirmation{Message: deleteRecordHint, ConfirmLabel: deleteRecordLabel, Destructive: true},
	))
	actions := []api.Action{remove}
	if engine == api.DictationEngineDevice {
		actions = []api.Action{api.Run(refRetryOnCloud, retryOnCloudTitle, args), remove}
	}
	title, subtitle := recordingTitle, fmt.Sprintf("%s · %d audio segments", formatTime(recording.CreatedAtMs), recording.SegmentCount)
	if recording.Failure != "" {
		title, subtitle = failedRecordingTitle, subtitle+" · "+recording.Failure
	}
	return api.Item{
		ID: recording.ID, Title: title, Subtitle: subtitle,
		Icon: "mic", Primary: &retry, Actions: actions,
	}
}

// transcriptItem is the row of a transcript: Enter opens it, and its menu copies or deletes it.
func transcriptItem(entry history.Entry) api.Item {
	copyAction := api.CopyText(copyTranscriptTitle, entry.Text, false)
	remove := api.Destructive(api.WithConfirmation(
		api.Run(refDeleteTranscript, "Delete Transcript", map[string]string{argID: entry.ID}),
		api.Confirmation{Message: deleteTextHint, ConfirmLabel: deleteTextLabel, Destructive: true},
	))
	open := api.PushView("View Transcript", transcriptPreview(entry))
	return api.Item{
		ID: entry.ID, Title: history.Title(entry.Text), Subtitle: formatTime(entry.CreatedAt), Icon: "file-text",
		Primary: &open, Actions: []api.Action{copyAction, remove},
	}
}

// transcriptPreview shows one transcript, with a copy action of its own.
func transcriptPreview(entry history.Entry) api.View {
	view := api.PreviewView(previewTitle, entry.Text)
	view.Subtitle = formatTime(entry.CreatedAt)
	view.Actions = []api.Action{api.CopyText(copyTranscriptTitle, entry.Text, false)}
	return view
}

func clearAction() api.Action {
	return api.Destructive(api.WithConfirmation(
		api.Run(refClearHistory, clearTitle, nil),
		api.Confirmation{Message: clearMessage, ConfirmLabel: clearLabel, Destructive: true},
	))
}

// formatTime is a saved time in the local zone, for the history's subtitles.
func formatTime(ms int64) string {
	return time.UnixMilli(ms).Format(timeLayout)
}

// openHistory shows the Dictation History list above the current page.
func (e Extension) openHistory(ctx api.Context) (api.Result, error) {
	return pushView(ctx, e.historyView(ctx)), nil
}

// retry transcribes a saved dictation again on the chosen engine. On This Device without its model ready keeps the
// audio and says where the model stands; the cloud is a separate action, never a silent fallback.
func (e Extension) retry(ctx api.Context, id string) (api.Result, error) {
	settings := readSettings(ctx)
	if settings.EngineUnreadable != nil {
		result := replaceView(ctx, e.historyView(ctx))
		result.Toast = &api.Toast{Message: settings.EngineUnreadable.Error(), Tone: "error"}
		return result, nil
	}
	engine := settings.Engine
	if engine == api.DictationEngineDevice {
		if notice := deviceModelNotice(ctx); notice != "" {
			result := replaceView(ctx, e.historyView(ctx))
			result.Toast = &api.Toast{Message: notRetriedMessage(notice), Tone: "error"}
			return result, nil
		}
	}
	return e.retryOn(ctx, id, engine)
}

// notRetriedMessage says why a retry on the device did not run, and where the cloud retry is.
func notRetriedMessage(notice string) string {
	return "Not retried: " + notice + ". To use the cloud, choose " + retryOnCloudTitle + " in the actions."
}

// retryOn transcribes a saved dictation on engine. The text takes the dictation's place in the history, with its id
// and time, and the audio is dropped; a failed or empty retry keeps the audio and says why.
func (e Extension) retryOn(ctx api.Context, id string, engine api.DictationEngine) (api.Result, error) {
	text, err := ctx.Dictation().RetryOn(id, engine)
	if err != nil {
		return toast(err.Error(), "error"), nil
	}
	if strings.TrimSpace(text) == "" {
		return toast("No speech detected", "error"), nil
	}
	if err := e.addEntry(ctx, e.recoveredEntry(ctx, id, text)); err != nil {
		return api.Result{}, err
	}
	if err := ctx.Dictation().DeleteRecording(id); err != nil {
		return api.Result{}, err
	}
	result := replaceView(ctx, e.historyView(ctx))
	result.Toast = &api.Toast{Message: "Transcription recovered", Tone: "success"}
	return result, nil
}

// recoveredEntry is the transcript of the saved dictation id, dated when the dictation was spoken. A dictation the host no
// longer lists is dated now.
func (e Extension) recoveredEntry(ctx api.Context, id, text string) history.Entry {
	entry := history.Entry{ID: id, Text: text, CreatedAt: ctx.Clock().Now().UnixMilli()}
	if saved, err := ctx.Dictation().Recordings(); err == nil {
		for _, recording := range saved {
			if recording.ID == id {
				entry.CreatedAt = recording.CreatedAtMs
			}
		}
	}
	return entry
}

// deleteRecording removes a saved dictation's audio, and shows the list without it.
func (e Extension) deleteRecording(ctx api.Context, id string) (api.Result, error) {
	if err := ctx.Dictation().DeleteRecording(id); err != nil {
		return api.Result{}, err
	}
	return replaceView(ctx, e.historyView(ctx)), nil
}

// deleteTranscript removes one transcript the user confirmed, and shows the list without it.
func (e Extension) deleteTranscript(ctx api.Context, id string) (api.Result, error) {
	var kept []history.Entry
	for _, entry := range e.readHistory(ctx) {
		if entry.ID != id {
			kept = append(kept, entry)
		}
	}
	if err := writeHistory(ctx, kept); err != nil {
		return api.Result{}, err
	}
	result := replaceView(ctx, e.historyView(ctx))
	result.Toast = &api.Toast{Message: "Transcript deleted", Tone: "success"}
	return result, nil
}

// clearHistory removes every transcript and every saved dictation.
func (e Extension) clearHistory(ctx api.Context) (api.Result, error) {
	if err := writeHistory(ctx, nil); err != nil {
		return api.Result{}, err
	}
	saved, err := ctx.Dictation().Recordings()
	if err != nil {
		return api.Result{}, err
	}
	for _, recording := range saved {
		if err := ctx.Dictation().DeleteRecording(recording.ID); err != nil {
			return api.Result{}, err
		}
	}
	result := replaceView(ctx, e.historyView(ctx))
	result.Toast = &api.Toast{Message: "Dictation history cleared", Tone: "success"}
	return result, nil
}

func toast(message, tone string) api.Result {
	return api.Result{Toast: &api.Toast{Message: message, Tone: tone}}
}
