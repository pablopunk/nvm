package shortcuts

import "github.com/pablopunk/nvm/native/internal/store"

// MachinePaletteFile is the store document that holds this machine's palette hotkey. The palette hotkey is the one
// shortcut that stays off the synced config.json, so each machine of one owner can open the palette its own way.
const MachinePaletteFile = "palette-hotkey.json"

// MachinePaletteDocument is the palette hotkey of this machine. A nil Palette means this machine has not chosen one
// yet, so the one in config.json applies.
type MachinePaletteDocument struct {
	Palette *string `json:"palette"`
}

// machinePalette keeps the palette hotkey in the machine-local store and every other shortcut in shared.
type machinePalette struct {
	shared Persistence
	local  *store.Collection[MachinePaletteDocument]
}

// OpenMachinePalette registers this machine's palette document in st.
func OpenMachinePalette(st *store.Store) *store.Collection[MachinePaletteDocument] {
	return store.Doc(st, MachinePaletteFile, 1, func() MachinePaletteDocument { return MachinePaletteDocument{} })
}

// WithMachinePalette returns the persistence that reads and writes the palette hotkey in local and everything else in
// shared. Until this machine has its own, the palette hotkey in shared becomes it, so a later sync does not change it.
func WithMachinePalette(shared Persistence, local *store.Collection[MachinePaletteDocument]) Persistence {
	return machinePalette{shared: shared, local: local}
}

// Load returns the shared document with this machine's palette hotkey.
func (m machinePalette) Load() (Document, error) {
	doc, err := m.shared.Load()
	doc.Palette = m.paletteOrAdopt(doc.Palette)
	return doc, err
}

// Update applies change with this machine's palette hotkey, writes the palette locally and the rest to shared.
func (m machinePalette) Update(change func(*Document)) error {
	var chosen string
	var paletteChanged bool
	err := m.shared.Update(func(doc *Document) {
		sharedPalette := doc.Palette
		doc.Palette = m.paletteOrAdopt(sharedPalette)
		before := doc.Palette
		change(doc)
		chosen, paletteChanged = doc.Palette, doc.Palette != before
		doc.Palette = sharedPalette
	})
	if err != nil || !paletteChanged {
		return err
	}
	return m.save(chosen)
}

// paletteOrAdopt returns this machine's palette hotkey. A machine without one adopts sharedPalette.
func (m machinePalette) paletteOrAdopt(sharedPalette string) string {
	stored, err := m.local.Load()
	if err == nil && stored.Palette != nil {
		return *stored.Palette
	}
	if err == nil && sharedPalette != "" {
		_ = m.save(sharedPalette)
	}
	return sharedPalette
}

func (m machinePalette) save(accelerator string) error {
	return m.local.Update(func(doc *MachinePaletteDocument) { doc.Palette = &accelerator })
}
