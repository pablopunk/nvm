package settings

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func rowIDs(rows []api.SettingRow) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

// TestPageRowsAreValidAndKeepTheirOrder checks the page validates, lists launch at login only when the OS supports it,
// and places the menu bar icon style after the update channel.
func TestPageRowsAreValidAndKeepTheirOrder(t *testing.T) {
	for _, supported := range []bool{true, false} {
		rows := pageRows(supported)
		if err := (api.SettingsSpec{Rows: rows}).Validate(); err != nil {
			t.Fatalf("supported=%v: page invalid: %v", supported, err)
		}
		ids := rowIDs(rows)
		hasLaunch := false
		for _, id := range ids {
			hasLaunch = hasLaunch || id == SettingLaunchAtLogin
		}
		if hasLaunch != supported {
			t.Fatalf("supported=%v: launch at login listed = %v", supported, hasLaunch)
		}
	}
	ids := rowIDs(pageRows(false))
	channel, style := indexOf(ids, SettingUpdateChannel), indexOf(ids, SettingMenuBarIconStyle)
	if style != channel+1 {
		t.Fatalf("menu bar icon style at %d, update channel at %d; want the style right after the channel", style, channel)
	}
}

func TestMenuBarStylesStartWithTheDefaultAndEndWithNone(t *testing.T) {
	if len(menuBarStyles) != 10 || menuBarStyles[0].Value != "dot-bolt" || menuBarStyles[9].Value != "none" {
		t.Fatalf("menu bar styles = %v; want nine styles starting with dot-bolt, then none", menuBarStyles)
	}
}

func indexOf(ids []string, id string) int {
	for i, candidate := range ids {
		if candidate == id {
			return i
		}
	}
	return -1
}

func TestTheMenuBarStyleRowShowsEachStylesGlyph(t *testing.T) {
	pictures := menuBarStylePictures()
	for _, style := range menuBarStyles {
		picture, ok := pictures[style.Value]
		if style.Value == "none" {
			if ok {
				t.Fatal("None has a glyph; want the row's icon")
			}
			continue
		}
		if !ok || picture.Light == "" || picture.Dark == "" {
			t.Fatalf("style %q has no glyph for both appearances", style.Value)
		}
	}
	if dot := pictures["dot-bolt"]; dot.Light == dot.Dark {
		t.Fatal("the tinted Dot Bolt glyph has one picture; want a white one for a dark palette")
	}
}
