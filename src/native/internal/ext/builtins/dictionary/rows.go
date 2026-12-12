package dictionary

import (
	"strconv"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// Row limits: a long entry stays scannable.
const (
	maxSenses   = 12
	maxSynonyms = 8
)

// rowsOf are the rows of an entry: its senses in the dictionary's order, then its synonyms. A remembered miss has none.
func rowsOf(word string, found entry) []api.Item {
	items := make([]api.Item, 0, len(found.Senses)+len(found.Synonyms))
	for i, one := range found.Senses {
		if i == maxSenses {
			break
		}
		items = append(items, senseItem(word, i, one))
	}
	if len(items) == 0 {
		return nil
	}
	for i, synonym := range found.Synonyms {
		if i == maxSynonyms {
			break
		}
		items = append(items, synonymItem(word, synonym))
	}
	return items
}

// senseItem is the row of one definition: the definition as the title, the example as the subtitle and the part of
// speech as the accessory. Enter copies the definition with its word and part of speech.
func senseItem(word string, index int, one sense) api.Item {
	item := api.Item{
		ID: "sense-" + strconv.Itoa(index), Title: one.Definition, Icon: "book-open",
		Accessories: []api.Accessory{{Text: one.PartOfSpeech}},
		Primary:     api.Primary(api.CopyText("Copy Definition", word+" ("+one.PartOfSpeech+"): "+one.Definition, false)),
	}
	if one.Example != "" {
		item.Subtitle = "“" + one.Example + "”"
		item.Actions = []api.Action{api.CopyText("Copy Example", one.Example, false)}
	}
	return item
}

// synonymItem is the row of a synonym. Enter copies it; the action menu looks it up.
func synonymItem(word, synonym string) api.Item {
	return api.Item{
		ID: "synonym-" + synonym, Title: synonym, Subtitle: "Synonym of " + word, Icon: "replace",
		Primary: api.Primary(api.CopyText("Copy Synonym", synonym, false)),
		Actions: []api.Action{api.Run(defineAction, "Define "+synonym, map[string]string{wordArg: synonym})},
	}
}
