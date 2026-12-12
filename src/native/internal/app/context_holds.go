package app

import (
	"strconv"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// maxContextHolds bounds what the host keeps for chats whose first message was never sent.
const maxContextHolds = 16

// contextHolds keeps what was captured for a chat about what the user looks at, in memory only. Text stays here and
// crosses the extension boundary as an opaque handle (chat.SnippetPathPrefix); a picture waits as the composer's seed
// for the host's own chat view alone. A hold ends when its message is sent, and the oldest go first past the bound.
type contextHolds struct {
	mu       sync.Mutex
	next     int
	snippets map[string]chat.Snippet
	seeds    map[string]contextSeed
	order    []string
}

// contextSeed is what a new chat's composer starts with.
type contextSeed struct {
	images []api.ChatImage
	files  []api.ChatFile
}

// hold keeps snippet and returns the chip that stands for it.
func (h *contextHolds) hold(snippet chat.Snippet) api.ChatFile {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.snippets == nil {
		h.snippets, h.seeds = map[string]chat.Snippet{}, map[string]contextSeed{}
	}
	h.next++
	handle := chat.SnippetPathPrefix + strconv.Itoa(h.next)
	h.snippets[handle] = snippet
	h.order = append(h.order, handle)
	for len(h.order) > maxContextHolds {
		delete(h.snippets, h.order[0])
		h.order = h.order[1:]
	}
	return api.ChatFile{Title: snippet.Name, Path: handle}
}

// seed records what chatID's composer starts with.
func (h *contextHolds) seed(chatID string, seed contextSeed) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seeds == nil {
		h.snippets, h.seeds = map[string]chat.Snippet{}, map[string]contextSeed{}
	}
	if len(h.seeds) >= maxContextHolds {
		clear(h.seeds)
	}
	h.seeds[chatID] = seed
}

// attach puts the composer seed of detail's chat on detail, for the host's own chat view.
func (h *contextHolds) attach(detail *api.ChatDetail) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if seed, ok := h.seeds[detail.ID]; ok {
		detail.DraftImages, detail.DraftFiles = seed.images, seed.files
	}
}

// resolve turns the held-snippet chips of attached into snippets, ends the holds of chatID and every handle it names,
// and keeps the other files. A handle that is no longer held is dropped.
func (h *contextHolds) resolve(chatID string, attached chat.Attachments) chat.Attachments {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.seeds, chatID)
	files := attached.Files[:0:0]
	for _, file := range attached.Files {
		if !chat.IsSnippetPath(file.Path) {
			files = append(files, file)
			continue
		}
		if snippet, ok := h.snippets[file.Path]; ok {
			attached.Snippets = append(attached.Snippets, snippet)
			delete(h.snippets, file.Path)
		}
	}
	attached.Files = files
	return attached
}

// snippetChips are the chips a transcript shows for the snippets of a message: their names, with no path.
func snippetChips(snippets []chat.Snippet) []api.ChatFile {
	chips := make([]api.ChatFile, 0, len(snippets))
	for _, snippet := range snippets {
		chips = append(chips, api.ChatFile{Title: snippet.Name})
	}
	return chips
}
