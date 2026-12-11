package agent

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// Picture is an image a tool result shows the model besides its text, such as a render of the widgets an extension
// draws: its MIME type, its base64 data, and a caption that says what it shows. A model reads it only when its route
// takes images (Setup.SeesPictures); the text must stand on its own without it.
type Picture struct {
	MimeType string
	Data     string
	Caption  string
}

// DataURL is the picture as a data URL, the form a chat route takes it in.
func (p Picture) DataURL() string {
	return "data:" + p.MimeType + ";base64," + p.Data
}

// picturesFor are the pictures of a result the model reads: none when the turn's model does not take images.
func (r *turnRun) picturesFor(result Result) []Picture {
	if !r.setup.SeesPictures || len(result.Pictures) == 0 {
		return nil
	}
	return result.Pictures
}

// picturesMessage is the user message that carries the pictures of a step's tool results, after the step's tool
// messages: a tool message carries only text on the chat route, and nothing may come between a call and its answer.
// It returns false when the step returned none.
func picturesMessage(calls []backend.ToolCall, pictures [][]Picture) (backend.Message, bool) {
	var captions []string
	var parts []backend.ContentPart
	for i, of := range pictures {
		for _, picture := range of {
			captions = append(captions, fmt.Sprintf("%s (%s)", picture.Caption, calls[i].Function.Name))
			parts = append(parts, backend.ImagePart(picture.DataURL()))
		}
	}
	if len(parts) == 0 {
		return backend.Message{}, false
	}
	text := "The tool calls above returned these pictures, in order: " + strings.Join(captions, "; ") + "."
	return backend.Message{Role: backend.RoleUser, Content: backend.PartsContent(append([]backend.ContentPart{backend.TextPart(text)}, parts...))}, true
}

// keepCallPictures holds the pictures of an engine's call until the engine reads them with CallPictures.
func (r *turnRun) keepCallPictures(callID string, pictures []Picture) {
	if len(pictures) == 0 {
		return
	}
	r.picturesMu.Lock()
	defer r.picturesMu.Unlock()
	if r.callPictures == nil {
		r.callPictures = map[string][]Picture{}
	}
	r.callPictures[callID] = pictures
}

// takeCallPictures returns and forgets the pictures of an engine's call.
func (r *turnRun) takeCallPictures(callID string) []Picture {
	r.picturesMu.Lock()
	defer r.picturesMu.Unlock()
	pictures := r.callPictures[callID]
	delete(r.callPictures, callID)
	return pictures
}
