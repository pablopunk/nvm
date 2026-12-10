package palette

import "github.com/egoist/mygo/ui"

// reorderRows hands v the ids of its rows in the order the user dragged them to: the rows at the indexes of rows, in
// order, moved before the row at index to. shown are the keys the list drew the drag from; a drop is refused when the
// rows on screen are no longer those, when the page is not on top, when the search field holds text, since the rows
// are then a filtered few, or when a row has no id to name it by.
func (p *Palette) reorderRows(v *View, shown []string, rows []int, to int) {
	if v.Reorder == nil || len(p.stack) == 0 || p.cur() != v || p.query.text() != "" || len(rows) == 0 {
		return
	}
	keys := p.resultKeys()
	if len(keys) != len(shown) {
		return
	}
	ids := make([]string, len(p.results))
	for i, it := range p.results {
		if it.ID == "" || keys[i] != shown[i] {
			return
		}
		ids[i] = it.ID
	}
	v.Reorder(ui.MoveItems(ids, rows, to), ids[rows[0]])
}
