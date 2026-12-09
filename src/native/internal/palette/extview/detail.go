package extview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// detailPane is the inspector beside the list for an item that has a detail. A nil detail has no pane. In a side-preview
// list the metadata is pinned to the pane's foot, as 1.x draws it.
func (s *Session) detailPane(detail *api.Detail) func(h search.Host) {
	if detail == nil {
		return nil
	}
	pinned := s.view.Presentation == api.PresentSidePreview
	return func(_ search.Host) {
		if detail.File != nil {
			s.drawFileDetail(*detail.File)
			return
		}
		s.drawDetail(*detail, s.images[imageRef(detail.Image)], pinned)
	}
}

// drawDetail shows a detail's title, subtitle, body (Markdown first, then plain text), facts, link card and video note,
// then its metadata rows. A pinned pane keeps the metadata below the scrolling body.
func (s *Session) drawDetail(detail api.Detail, image *ui.Bitmap, pinned bool) {
	ui.ScrollView().Style(style.Grow(1)).Children(func() {
		s.drawDetailBody(detail, image, !pinned)
	})
	if pinned {
		drawMetadataFooter(detail.Metadata)
	}
}

// drawDetailBody is the scrolling part of a detail pane. Its metadata rows follow the body unless they are pinned. Its
// text is selectable, so part of a clipboard entry or any other detail can be copied.
func (s *Session) drawDetailBody(detail api.Detail, image *ui.Bitmap, withMetadata bool) {
	t := design.Tokens()
	ui.Column().Style(style.Gap(8)).Selectable().Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if image != nil {
			ui.Image(image).Style(style.Height(120))
		}
		if detail.Title != "" {
			// TODO(mygo 1.0): .TextColor(t.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(detail.Title).Style(style.FontSize(13), style.TextColor(t.Strong))
		}
		if detail.Subtitle != "" {
			// TODO(mygo 1.0): .TextColor(t.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(detail.Subtitle).Style(style.FontSize(11), style.TextColor(t.Tertiary))
		}
		drawDetailText(detail, s.markdown)
		drawFacts(detail.Facts)
		if detail.Link != nil {
			s.drawLinkCard(*detail.Link)
		}
		if detail.Video != "" {
			// TODO(mygo 1.0): .TextColor(t.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("Video is not drawn in this build.").Style(style.FontSize(11), style.TextColor(t.Tertiary))
		}
		if withMetadata {
			drawMetadataRows(detail.Metadata)
		}
	})
}

// drawMetadataFooter is the metadata of a pinned pane: a rule and the rows, under the scrolling body.
func drawMetadataFooter(rows []api.Metadata) {
	if len(rows) == 0 {
		return
	}
	ui.Column().Style(style.Gap(8), style.Padding(8, 0, 0, 0)).Selectable().Children(func() {
		drawMetadataRows(rows)
	})
}

// DetailFor is the detail pane of a row that is not in a view: a root row or a search row of extension extID. Nil when
// the item has no detail.
func DetailFor(deps Deps, extID string, detail *api.Detail) func(h search.Host) {
	return NewSession(deps, extID, api.View{}).detailPane(detail)
}

// drawFacts draws the facts of a detail as a column of labels over large values, the layout of a calculator answer.
func drawFacts(facts []api.Fact) {
	if len(facts) == 0 {
		return
	}
	t := design.Tokens()
	ui.Column().Style(style.Gap(10)).Children(func() {
		for _, fact := range facts {
			ui.Column().Style(style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fact.Label).Style(style.FontSize(11), style.TextColor(t.Muted))
				// TODO(mygo 1.0): .TextColor(t.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fact.Value).Style(style.FontSize(13), style.TextColor(t.Strong))
			})
		}
	})
}

// drawDetailText draws the body of a detail: its Markdown when it has any, else its plain text at the palette's body size.
func drawDetailText(detail api.Detail, md *markdown.Options) {
	t := design.Tokens()
	switch {
	case detail.Markdown != "":
		markdown.View(detail.Markdown, md)
	case detail.Text != "":
		// TODO(mygo 1.0): .TextColor(t.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(detail.Text).Style(style.FontSize(13), style.TextColor(t.Primary))
	}
}

// drawMetadataRows draws the metadata rows in order.
func drawMetadataRows(rows []api.Metadata) {
	for _, row := range rows {
		drawMetadata(row)
	}
}

// drawMetadata draws one labelled row. A separator is a divider; a link keeps its URL as its value.
func drawMetadata(row api.Metadata) {
	t := design.Tokens()
	if row.Kind == api.MetadataSeparator {
		ui.Divider()
		return
	}
	if row.Label != "" {
		// TODO(mygo 1.0): .TextColor(t.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(row.Label).Style(style.FontSize(11), style.TextColor(t.Tertiary))
	}
	value := row.Value
	if row.Kind == api.MetadataLink && row.URL != "" && value == "" {
		value = row.URL
	}
	// TODO(mygo 1.0): .TextColor(t.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(value).Style(style.FontSize(12), style.TextColor(t.Secondary))
}
