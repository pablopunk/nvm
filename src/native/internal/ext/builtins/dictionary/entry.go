package dictionary

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// endpoint is the dictionaryapi.dev entry lookup; the word is appended escaped.
const endpoint = "https://api.dictionaryapi.dev/api/v2/entries/en/"

// cacheTTL keeps a definition for a day; a word that has none is remembered for an hour, so a typo is not asked again
// on every keystroke.
const (
	cacheTTL    = 24 * time.Hour
	missTTL     = time.Hour
	cachePrefix = "entry:"
)

// maxWordRunes bounds a lookup: the dictionary holds words and short phrases.
const maxWordRunes = 48

// entry is the part of a dictionary answer the rows show: the word, its senses and its synonyms.
type entry struct {
	Word     string   `json:"word"`
	Senses   []sense  `json:"senses"`
	Synonyms []string `json:"synonyms"`
}

// sense is one definition of a word.
type sense struct {
	PartOfSpeech string `json:"partOfSpeech"`
	Definition   string `json:"definition"`
	Example      string `json:"example,omitempty"`
}

// lookupState says how a lookup ended.
type lookupState int

const (
	lookupFound lookupState = iota
	lookupMissing
	lookupUnreachable
)

// normalizeWord lowercases a typed word and checks it is made of letters, spaces, hyphens and apostrophes.
func normalizeWord(text string) (string, bool) {
	word := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if word == "" || len([]rune(word)) > maxWordRunes {
		return "", false
	}
	for _, r := range word {
		if !unicode.IsLetter(r) && r != ' ' && r != '-' && r != '\'' {
			return "", false
		}
	}
	return word, true
}

// cachedEntry reads a word from the cache. A remembered miss is a hit with no senses.
func cachedEntry(ctx api.Context, word string) (entry, bool) {
	value, ok := ctx.Cache().Get(cachePrefix + word)
	if !ok {
		return entry{}, false
	}
	return decodeCached(value)
}

// decodeCached reads the JSON a lookup stored.
func decodeCached(value any) (entry, bool) {
	text, ok := value.(string)
	if !ok {
		return entry{}, false
	}
	var found entry
	if json.Unmarshal([]byte(text), &found) != nil {
		return entry{}, false
	}
	return found, true
}

// storeEntry caches a lookup result as JSON.
func storeEntry(ctx api.Context, word string, found entry, ttl time.Duration) {
	raw, err := json.Marshal(found)
	if err != nil {
		return
	}
	ctx.Cache().Set(cachePrefix+word, string(raw), ttl)
}

// fetchEntry asks the dictionary for a word and caches the answer. A network failure falls back to a stale copy.
func fetchEntry(ctx api.Context, word string) (entry, lookupState) {
	response, err := ctx.Network().Fetch(api.FetchRequest{URL: endpoint + url.PathEscape(word), TimeoutMs: 8000})
	if err != nil || response.Status >= 500 || response.Status == 429 {
		return staleEntry(ctx, word)
	}
	found, ok := parseEntry(response.Body)
	if response.Status != 200 || !ok {
		storeEntry(ctx, word, entry{Word: word}, missTTL)
		return entry{}, lookupMissing
	}
	storeEntry(ctx, word, found, cacheTTL)
	return found, lookupFound
}

// staleEntry is the expired copy of a word, when the cache still holds one.
func staleEntry(ctx api.Context, word string) (entry, lookupState) {
	if value, ok := ctx.Cache().Stale(cachePrefix + word); ok {
		if found, decoded := decodeCached(value); decoded && len(found.Senses) > 0 {
			return found, lookupFound
		}
	}
	return entry{}, lookupUnreachable
}

// apiEntry mirrors the dictionaryapi.dev answer, which is a list of entries.
type apiEntry struct {
	Word     string `json:"word"`
	Meanings []struct {
		PartOfSpeech string `json:"partOfSpeech"`
		Definitions  []struct {
			Definition string   `json:"definition"`
			Example    string   `json:"example"`
			Synonyms   []string `json:"synonyms"`
		} `json:"definitions"`
		Synonyms []string `json:"synonyms"`
	} `json:"meanings"`
}

// parseEntry folds the answer's entries into one entry. A body that is not a list of entries, such as the not-found
// notice, has no senses.
func parseEntry(body string) (entry, bool) {
	var entries []apiEntry
	if json.Unmarshal([]byte(body), &entries) != nil {
		return entry{}, false
	}
	var out entry
	seen := map[string]bool{}
	addSynonyms := func(words []string) {
		for _, word := range words {
			if word = strings.TrimSpace(word); word != "" && !seen[word] {
				seen[word] = true
				out.Synonyms = append(out.Synonyms, word)
			}
		}
	}
	for _, raw := range entries {
		if out.Word == "" {
			out.Word = raw.Word
		}
		for _, meaning := range raw.Meanings {
			addSynonyms(meaning.Synonyms)
			for _, definition := range meaning.Definitions {
				out.Senses = append(out.Senses, sense{PartOfSpeech: meaning.PartOfSpeech, Definition: definition.Definition, Example: definition.Example})
				addSynonyms(definition.Synonyms)
			}
		}
	}
	return out, len(out.Senses) > 0
}
