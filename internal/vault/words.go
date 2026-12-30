package vault

import (
	"slices"
	"strings"
)

// kindWord is a word the user added for the spell checker, in Title. It is a word the user wrote, so it is in the vault and not in the dictionary of Windows. Versions up to 0.5.0 keep it as it is and do not show it.
const kindWord = "word"

// wordItems are the items of a word, whatever its capitals, or of all words if it is "". Two devices can each make one for the same word.
func (v *Vault) wordItems(word string) (ids, words []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for id, e := range v.notes {
		if e.note.Kind == kindWord && !e.note.Deleted && (word == "" || strings.EqualFold(e.note.Title, word)) {
			ids, words = append(ids, id), append(words, e.note.Title)
		}
	}
	return ids, words
}

// Words returns the user's own words in alphabetical order.
func (v *Vault) Words() []string {
	_, words := v.wordItems("")
	slices.SortFunc(words, func(a, b string) int {
		if by := strings.Compare(strings.ToLower(a), strings.ToLower(b)); by != 0 {
			return by
		}
		return strings.Compare(a, b)
	})
	return slices.CompactFunc(words, strings.EqualFold)
}

func (v *Vault) AddWord(word string) error {
	word = strings.TrimSpace(word)
	if word == "" {
		return nil
	}
	if ids, _ := v.wordItems(word); len(ids) > 0 {
		return nil
	}
	n := v.NewNote()
	n.Kind, n.Title = kindWord, word
	_, err := v.Save(n)
	return err
}

func (v *Vault) DeleteWord(word string) error {
	if word == "" {
		return nil
	}
	ids, _ := v.wordItems(word)
	for _, id := range ids {
		if err := v.Delete(id); err != nil {
			return err
		}
	}
	return nil
}
