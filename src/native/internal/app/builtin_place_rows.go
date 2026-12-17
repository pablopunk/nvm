package app

import (
	placesbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/places"
	"github.com/pablopunk/nvm/native/internal/search"
)

// builtInPlaceRow resolves a Places item from the same host service that supplies the built-in provider.
// Its actions go through the normal extension-row conversion and palette dispatch.
func (p *App) builtInPlaceRow(rowID string) (search.Item, bool) {
	m := p.extensionManager()
	if m == nil || !m.IsBuiltIn(placesbuiltin.ID) || p.systemSvc == nil {
		return search.Item{}, false
	}
	item, ok := placesbuiltin.ItemByID(p.systemPlaces(), rowID)
	if !ok || !m.OperationsSupported(item.Requires) {
		return search.Item{}, false
	}
	manifest := placesbuiltin.Extension{}.Manifest()
	row := extensionRow(p, m, manifest.ID, manifest.Title, nil, item, nil)
	return row, len(row.Actions) > 0
}
