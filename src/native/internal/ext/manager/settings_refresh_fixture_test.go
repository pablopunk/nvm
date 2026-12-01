package manager

import (
	"context"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// TestTheRefreshingSettingsFixtureRunsThroughAChild runs the refreshing settings page fixture in a child process: the
// page refreshes through its progress, its refresh stops at the failure, which offers Retry Download, Retry starts the
// page again in place, and Open Details navigates away to a list. The host validates every page it answers.
func TestTheRefreshingSettingsFixtureRunsThroughAChild(t *testing.T) {
	const id = "acme.settingsrefresh"
	h := newHarness(t)
	if err := h.m.Install(id, fixtureContents(t, id), true); err != nil {
		t.Fatalf("Install: %v", err)
	}
	h.waitRunning(id)
	run := func(ref string) api.Result {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
		defer cancel()
		result, failure, err := h.m.Run(ctx, id, api.Invocation{Ref: api.ActionRef{ID: ref}})
		if err != nil || failure != nil || result.View == nil {
			t.Fatalf("Run %s: err %v failure %+v view %+v", ref, err, failure, result.View)
		}
		return result
	}
	download := func(view *api.View) api.SettingRow {
		t.Helper()
		if view.Kind != api.ViewSettings || view.Settings == nil || view.Settings.Rows[0].Kind != api.SettingRowStatus {
			t.Fatalf("view %+v; want a settings page that starts with the download's status", view)
		}
		return view.Settings.Rows[0]
	}

	opened := run("open").View
	if download(opened).Accessory != "0%" || opened.Refresh == nil || opened.Refresh.Ref.ID != "progress" {
		t.Fatalf("opened %+v; want 0%% and a refresh", opened)
	}
	halfway := run("progress").View
	if download(halfway).Accessory != "50%" || halfway.Refresh == nil {
		t.Fatalf("halfway %+v; want 50%% and the refresh kept", halfway)
	}
	failed := run("progress").View
	if download(failed).Accessory != "Failed" || failed.Refresh != nil || failed.Settings.Rows[2].Title != "Retry Download" {
		t.Fatalf("failed %+v; want the failure, Retry Download and no refresh", failed)
	}
	retried := run("retry-download")
	if retried.Navigation != api.NavReplace || download(retried.View).Accessory != "0%" || retried.View.Refresh == nil {
		t.Fatalf("retry %+v; want the page started again in place", retried)
	}
	details := run("open-details")
	if details.Navigation != api.NavPush || details.View.Kind != api.ViewList {
		t.Fatalf("details %+v; want a list pushed above the page", details)
	}
}
