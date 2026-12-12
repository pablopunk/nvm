package chat

import (
	"path/filepath"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// FileLimit is how many files a message carries by path, besides its pictures.
const FileLimit = 8

// FileLimitCopy refuses a file past FileLimit.
const FileLimitCopy = "Attach no more than 8 files"

// File is a file attached to a message by its path. The model sees the path and reads the file with its file tools, so
// a file of any kind may be attached and its content never travels with the message itself.
type File struct {
	Name string `json:"name,omitempty"`
	Path string `json:"path"`
}

// NewFile is the file at path, named by its base name.
func NewFile(path string) File {
	return File{Name: filepath.Base(path), Path: path}
}

// Attachments are what a message carries besides its text: pictures the model sees, and files it reads by path.
type Attachments struct {
	Images []Image
	Files  []File
	// Snippets are text the host captured for the message; they travel as labelled blocks, not as files.
	Snippets []Snippet
}

// Empty reports whether nothing is attached.
func (a Attachments) Empty() bool {
	return len(a.Images) == 0 && len(a.Files) == 0 && len(a.Snippets) == 0
}

// SendAttached sends text with what it carries. typedByUser marks text the human typed into the composer (see
// SendTypedByUser). A message may be attachments alone.
func (s *Service) SendAttached(id, text string, attached Attachments, typedByUser bool) error {
	return s.send(id, text, attached, typedByUser)
}

// AddFiles returns attached with incoming appended, skipping a path already attached, as many as FileLimit allows, and
// the copy of the limit when it refused one.
func AddFiles(attached, incoming []File) ([]File, string) {
	out := append([]File(nil), attached...)
	for _, file := range incoming {
		if hasFile(out, file.Path) {
			continue
		}
		if len(out) >= FileLimit {
			return out, FileLimitCopy
		}
		out = append(out, file)
	}
	return out, ""
}

func hasFile(files []File, path string) bool {
	for _, file := range files {
		if file.Path == path {
			return true
		}
	}
	return false
}

// fileNote tells the model which files the user attached and that it reads them itself.
func fileNote(files []File) string {
	var b strings.Builder
	b.WriteString("[Attached files. Read them with your file tools before answering:")
	for _, file := range files {
		b.WriteString("\n- ")
		b.WriteString(file.Path)
	}
	b.WriteString("]")
	return b.String()
}

// attachmentPrompt asks about a message sent with attachments and no words.
func attachmentPrompt(message Message) string {
	if len(message.Images) > 0 {
		return picturePrompt(len(message.Images))
	}
	if len(message.Snippets) > 0 && len(message.Files) == 0 {
		return "Look at the attached context."
	}
	if len(message.Files) == 1 {
		return "Look at the attached file."
	}
	return "Look at the attached files."
}

// FilesFromAPI maps the files of a chat turn as the extension API carries them.
func FilesFromAPI(files []api.ChatFile) []File {
	out := make([]File, 0, len(files))
	for _, file := range files {
		out = append(out, File{Name: file.Title, Path: file.Path})
	}
	return out
}

// APIFiles maps files to the extension API's form.
func APIFiles(files []File) []api.ChatFile {
	out := make([]api.ChatFile, 0, len(files))
	for _, file := range files {
		out = append(out, api.ChatFile{Title: file.Name, Path: file.Path})
	}
	return out
}
