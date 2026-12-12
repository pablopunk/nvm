package builder

import (
	"context"
	"encoding/base64"
	"log"
	"slices"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/widgetcard"
)

// widgetPreviewTimeout bounds the one render of an installed extension's widgets: its child's start and one Widgets
// call within its own budget.
const widgetPreviewTimeout = 10 * time.Second

// widgetPreviewScale is the scale of the picture of the cards: sharp enough to read their text.
const widgetPreviewScale = 2

// widgetPreviewCaption says what the picture of a write shows.
const widgetPreviewCaption = "Widget layout under the search field, with content masked"

// previewWidgets runs the Widgets of an extension just installed once, through its normal child, and returns what the
// model learns from it: a layout report it always reads, and a picture of the cards for a model that takes images.
// It returns nothing for an extension without widgets. The cards are laid out and drawn on the UI thread, which owns
// the toolkit; their art is left out, so the preview never fetches.
func (w *Workshop) previewWidgets(ctx context.Context, id string, methods []string) (string, []agent.Picture) {
	if !slices.Contains(methods, protocol.MethodWidgets) {
		return "", nil
	}
	renderCtx, cancel := context.WithTimeout(ctx, widgetPreviewTimeout)
	defer cancel()
	widgets, failure, err := w.extensions.Widgets(renderCtx, id)
	var preview widgetcard.Preview
	var png []byte
	measured := w.onUI(ctx, func() {
		switch {
		case err != nil:
			preview = widgetcard.Failed()
		case failure != nil && failure.Code == api.CodeInvalid:
			preview = widgetcard.Refused(failure.Message)
		case failure != nil:
			preview = widgetcard.Failed()
		default:
			preview = widgetcard.Of(widgets)
		}
		if len(preview.Cards) > 0 {
			var drawErr error
			if png, drawErr = design.RenderWidgetStrip(preview.Cards, false, widgetPreviewScale); drawErr != nil {
				log.Println("builder: could not draw the widget preview:", drawErr)
			}
		}
	})
	if !measured {
		return "", nil
	}
	if len(png) == 0 {
		return preview.Text, nil
	}
	return preview.Text, []agent.Picture{{MimeType: "image/png", Data: base64.StdEncoding.EncodeToString(png), Caption: widgetPreviewCaption}}
}
