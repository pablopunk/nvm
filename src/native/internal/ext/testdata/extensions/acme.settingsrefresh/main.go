package main

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// acme.settingsrefresh is the dev fixture of a refreshing settings page. Its root row opens a page that follows a
// pretend download on its refresh: 0%, then 50%, then a failure that offers Retry Download and stops the refresh. The
// download is a status row, which only says where it stands. Open Details navigates away, which stops the page's
// refresh until the page is shown again. The download's step is per-process state, so it lives in a package variable.

const (
	rootTitle        = "Settings fixture: refreshing page"
	refOpen          = "open"
	refProgress      = "progress"
	refRetryDownload = "retry-download"
	refOpenDetails   = "open-details"
	progressStepMs   = 500
	failedStep       = 2
)

var downloadStep int

func SearchItems(ctx api.Context, query string) ([]api.Item, error) {
	if !strings.Contains(strings.ToLower(rootTitle), strings.ToLower(query)) {
		return nil, nil
	}
	return []api.Item{{ID: refOpen, Title: rootTitle, Primary: api.Primary(api.Run(refOpen, "Open", nil))}}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	switch in.Ref.ID {
	case refOpen:
		downloadStep = 0
		return pageResult(), nil
	case refProgress:
		if downloadStep < failedStep {
			downloadStep++
		}
		return pageResult(), nil
	case refRetryDownload:
		downloadStep = 0
		view := progressPage()
		return ctx.Navigation().Replace(&view), nil
	case refOpenDetails:
		details := api.ListView("Download details", api.Item{ID: "step", Title: fmt.Sprintf("Step %d of %d", downloadStep, failedStep)})
		return ctx.Navigation().Push(&details), nil
	}
	return api.Result{}, nil
}

func pageResult() api.Result {
	view := progressPage()
	return api.Result{View: &view}
}

// progressPage is the page as the download stands: the download's status, the details row, and while the download
// runs, a refresh; after the failure, Retry Download instead.
func progressPage() api.View {
	details := api.Run(refOpenDetails, "Open Details", nil)
	rows := []api.SettingRow{
		downloadStatusRow(),
		{ID: "details", Kind: api.SettingRowAction, Title: "Details", Action: &details},
	}
	if downloadStep >= failedStep {
		retry := api.Run(refRetryDownload, "Retry Download", nil)
		rows = append(rows, api.SettingRow{ID: "retry", Kind: api.SettingRowAction, Title: "Retry Download", Action: &retry})
	}
	view := api.SettingsView("Refreshing settings fixture", rows...)
	if downloadStep < failedStep {
		view.Refresh = &api.Refresh{IntervalMs: progressStepMs, Ref: &api.ActionRef{ID: refProgress}}
	}
	return view
}

func downloadStatusRow() api.SettingRow {
	row := api.SettingRow{ID: "download", Kind: api.SettingRowStatus, Title: "Download"}
	if downloadStep >= failedStep {
		row.Accessory, row.Subtitle = "Failed", "The fixture's server closed the connection."
		return row
	}
	row.Accessory = fmt.Sprintf("%d%%", downloadStep*50)
	return row
}
