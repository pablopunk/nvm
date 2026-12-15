package account

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/backend/auth"
	"github.com/pablopunk/nvm/native/internal/search"
)

// connectedRows shows the signed-in account, its details, and the way out.
func connectedRows(s auth.Snapshot, a Actions) []search.Item {
	items := []search.Item{{
		Title:    "Signed in as " + s.Email,
		Subtitle: accountSummary(s),
		Icon:     "user",
	}}
	if s.Account.Error != "" {
		items = append(items, search.Item{Title: "Account details unavailable", Subtitle: s.Account.Error, Icon: "bell"})
	}
	items = append(items,
		search.Item{Title: "Refresh account details", Subtitle: "Credits and plan from the backend", Icon: "clock", Actions: actionIf(a.Refresh)},
		search.Item{Title: "Log out of Nevermind", Subtitle: "Signed in as " + s.Email, Icon: "user", Actions: actionIf(a.SignOut)},
	)
	return items
}

// accountSummary is the one-line account description: the plan and the balance, each only when the backend reported
// it. An unknown plan is left out rather than named, so the line never reads like an error.
func accountSummary(s auth.Snapshot) string {
	var parts []string
	if s.Account.Plan != "" {
		parts = append(parts, "Plan "+s.Account.Plan)
	}
	if s.Account.HasBalance {
		parts = append(parts, fmt.Sprintf("%d credits", s.Account.Balance))
	}
	return strings.Join(parts, " · ")
}

// signedOutRows shows the sign-in as it stands: the way in, a flow in progress, or how the last flow ended.
func signedOutRows(s auth.Snapshot, a Actions) []search.Item {
	switch s.SignIn.Phase {
	case auth.PhaseStarting:
		return []search.Item{{Title: "Preparing sign-in", Subtitle: "Requesting a one-time verification code…", Icon: "user"}}
	case auth.PhasePending:
		return pendingRows(s.SignIn, a)
	case auth.PhaseDenied:
		return endedRows(a, "Sign-in was denied", "")
	case auth.PhaseExpired:
		return endedRows(a, "Sign-in code expired", "")
	case auth.PhaseCancelled:
		return endedRows(a, "Sign-in cancelled", "")
	case auth.PhaseFailed:
		return endedRows(a, "Sign-in could not be started", s.SignIn.Message)
	default:
		return []search.Item{{
			Title:    "Log in to Nevermind",
			Subtitle: "Connect this device to your Nevermind account",
			Icon:     "user",
			Actions:  actionIf(a.StartSignIn),
		}}
	}
}

// pendingRows shows the code and the page while the user approves in the browser.
func pendingRows(sign auth.SignInState, a Actions) []search.Item {
	open := search.Item{ID: "open-verification", Title: "Open verification page", Subtitle: "Retry opening the sign-in page in your browser", Icon: "link", Actions: actionIf(a.OpenVerification)}
	status := search.Item{Title: "Waiting for approval", Subtitle: "Approve this device in your browser. This view updates automatically.", Icon: "user"}
	manual := []search.Item{
		{Title: "Verification URL", Subtitle: sign.VerificationURL, Icon: "link"},
		{Title: "One-time user code", Subtitle: sign.Code, Icon: "lock"},
	}
	if sign.BrowserOpenFailed {
		status = search.Item{Title: "Browser could not be opened", Subtitle: "Open the verification URL manually.", Icon: "user"}
		if a.OpenVerification != nil {
			open.Subtitle = status.Title
			status = open
		}
	} else {
		manual = append(manual, open)
	}
	rows := append([]search.Item{status}, manual...)
	return append(rows, search.Item{Title: "Cancel sign-in", Subtitle: "Stop waiting for device approval", Icon: "x", Actions: actionIf(a.CancelSignIn)})
}

func endedRows(a Actions, title, detail string) []search.Item {
	if a.StartSignIn == nil {
		return []search.Item{{Title: title, Subtitle: detail, Icon: "user"}}
	}
	reason := title
	if detail != "" {
		reason += ". " + detail
	}
	return []search.Item{{ID: "start-sign-in", Title: "Start a new sign-in", Subtitle: reason, Icon: "user", Actions: actionIf(a.StartSignIn)}}
}
