package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// galleryRows shows the list row in each of its states, and the icon tile in each of its forms.
func galleryRows() {
	Section("Row: default, selected, prominent")
	Row(RowData{Title: "Default row", Subtitle: "Subtitle in the tertiary ink", Tile: TileData{Glyph: "AB"}, Tone: "blue"})
	Row(RowData{Title: "Selected row", Subtitle: "Warm plate with a gold edge", Tile: TileData{Icon: "clipboard"}, Tone: "blue", Selected: true, ShowEnter: true})
	Row(RowData{Title: "Automate", Subtitle: "Prominent, accent tint", Tile: TileData{Icon: "zap"}, Tone: "yellow", Prominent: true})
	Row(RowData{Title: "Automate", Subtitle: "Prominent and selected", Tile: TileData{Icon: "zap"}, Tone: "yellow", Prominent: true, Selected: true, ShowEnter: true})
	Section("Row: accessory, tinted title, section header")
	Row(RowData{Title: "Pinned clipboard item", Subtitle: "Copied 3m ago · Text", Accessory: "Pinned", Tile: TileData{Icon: "clipboard"}, Tone: "blue", TintTitle: true})
	Row(RowData{Section: "Commands", Title: "Tinted title", Subtitle: "Tone purple", Tile: TileData{Icon: "puzzle"}, Tone: "purple", TintTitle: true})
	Section("Row: hover and long text")
	Row(RowData{Title: "Hovered row", Subtitle: "The hover golden moves the pointer here", Tile: TileData{Glyph: "HO"}})
	Row(RowData{
		Title:     "A very long title that keeps going past the end of the row so that it must end in an ellipsis",
		Subtitle:  "A subtitle that is also much longer than the row can show, and must be cut rather than wrapped",
		Accessory: "Accessory",
		Tile:      TileData{Glyph: "LT"},
	})
	Section("Row: picture and file icon")
	Row(RowData{Title: "Image preview", Subtitle: "Image 64×64", Tile: TileData{Image: galleryImage()}})
	Row(RowData{Title: "File icon", Subtitle: "The system icon of a file", Tile: TileData{FileIcon: galleryFileIcon()}})
	Section("Tile: the forms of the icon tile")
	ui.Row().Style(s.Gap(10)).Children(func() {
		Tile(TileData{Icon: "search"})
		Tile(TileData{Glyph: "GH", Tone: "green"})
		Tile(TileData{Icon: "zap", Tone: "yellow", Prominent: true})
		Tile(TileData{Image: galleryImage()})
		Tile(TileData{FileIcon: galleryFileIcon()})
	})
}
