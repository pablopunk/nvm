package palette

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// shownItems are the list's items with the index of each key, so a row finds its item at once.
type shownItems struct {
	items []listItem
	keys  []string
	index map[string]int
}

func indexShownItems(items []listItem) shownItems {
	shown := shownItems{items: items, keys: make([]string, len(items)), index: make(map[string]int, len(items))}
	for i, it := range items {
		shown.keys[i] = it.key
		shown.index[it.key] = i
	}
	return shown
}

func sameShownItems(a, b shownItems) bool { return slices.Equal(a.items, b.items) }

// of is the item of key, or none when the key is gone.
func (s shownItems) of(key string) listItem {
	if i, ok := s.index[key]; ok {
		return s.items[i]
	}
	return listItem{key: key}
}

func rowKeyIdentity(key string) string { return key }

// drawRowFollowingItsContent keeps a result's row mounted for as long as its key is listed: the list is keyed by the
// key alone, and only the row's content and name follow the item under the key, as the title of a query fallback does
// with each key typed. Assistive technology and the rig see one row throughout.
func (p *Palette) drawRowFollowingItsContent(items *ui.Memo[shownItems], key string, r ui.ListRow) {
	r.Element().Label(func() string { return items.Get().of(key).title })
	ui.DynamicOn(func() listItem { return items.Get().of(key) }, p.drawRow)
}
