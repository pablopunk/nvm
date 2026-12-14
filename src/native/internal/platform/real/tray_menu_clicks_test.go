package real

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestTrayMenuOpensOnDemandAndRestoresClickActionsWhenCleared(t *testing.T) {
	var seen []string
	var clicks trayMenuClicks
	clicks.setPrimary(func() { seen = append(seen, "primary") })
	clicks.setSecondary(func() { seen = append(seen, "secondary") })
	popup := func(rows []platform.MenuItem) {
		seen = append(seen, rows[0].Label)
	}
	clicks.setMenu([]platform.MenuItem{{Label: "first"}}, popup)
	if len(seen) != 0 {
		t.Fatalf("menu opened during setup: %v", seen)
	}
	clicks.primaryClicked()
	clicks.setMenu([]platform.MenuItem{{Label: "updated"}}, popup)
	clicks.secondaryClicked()
	clicks.setMenu(nil, popup)
	clicks.primaryClicked()
	clicks.secondaryClicked()
	if !slices.Equal(seen, []string{"first", "updated", "primary", "secondary"}) {
		t.Fatalf("clicks = %v", seen)
	}
}

func TestTrayPopupCanReplaceItsOwnMenu(t *testing.T) {
	var clicks trayMenuClicks
	var seen []string
	clicks.setMenu([]platform.MenuItem{{Label: "old"}}, func(rows []platform.MenuItem) {
		seen = append(seen, rows[0].Label)
		clicks.setMenu([]platform.MenuItem{{Label: "new"}}, func(rows []platform.MenuItem) {
			seen = append(seen, rows[0].Label)
		})
	})
	clicks.primaryClicked()
	clicks.primaryClicked()
	if !slices.Equal(seen, []string{"old", "new"}) {
		t.Fatalf("clicks = %v", seen)
	}
}
