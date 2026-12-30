// Package spell checks words with the spell checker that is part of Windows. It runs on the device: no word leaves it, and none is written into Windows' own dictionary, which is not encrypted.
package spell

import (
	"errors"
	"slices"
	"strings"
)

// ErrUnavailable says that this computer has no spell checker.
var ErrUnavailable = errors.New("this computer has no spell checker")

// mix takes the first of each list, then the second, so that no language hides the others.
func mix(lists [][]string, most int) (out []string) {
	for i := range most {
		for _, list := range lists {
			if i < len(list) && len(out) < most && !slices.Contains(out, list[i]) {
				out = append(out, list[i])
			}
		}
	}
	return out
}

// mark says which languages are the user's: the same, or else the first of the same language in another country.
func mark(all []Language, own []string) {
	for _, tag := range own {
		at := slices.IndexFunc(all, func(l Language) bool { return strings.EqualFold(l.Tag, tag) })
		if at < 0 {
			base, _, _ := strings.Cut(tag, "-")
			at = slices.IndexFunc(all, func(l Language) bool {
				of, _, _ := strings.Cut(l.Tag, "-")
				return strings.EqualFold(of, base)
			})
		}
		if at >= 0 {
			all[at].Usual = true
		}
	}
}

// Language is one that words can be checked in.
type Language struct {
	Tag  string // such as id-ID
	Name string // in the language itself
	// Usual says that it is one of the user's, by what Windows was told.
	Usual bool
}

// Checker finds words that are written wrong. Its methods may be called from any goroutine, and take their time.
type Checker interface {
	Languages() ([]Language, error)
	// Wrong returns those of the words that none of the languages knows.
	Wrong(languages, words []string) ([]string, error)
	// Suggest returns what a word may have been meant to be, the most likely first.
	Suggest(languages []string, word string) ([]string, error)
}
