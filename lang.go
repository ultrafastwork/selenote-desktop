package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/ultrafastwork/selenote-desktop/internal/archive"
	"github.com/ultrafastwork/selenote-desktop/internal/notesnook"
)

// The app is written in English, and other languages are lists from its English texts. NSGo's own way needs a name for every text and its tool for every change, and has no words of its own in Indonesian yet.
//
//go:embed lang/id.json
var indonesian []byte

// language is one that the app can speak besides English.
type language struct {
	tag    string
	texts  map[string]string
	months [12]string // in full; the first three letters are the short ones
}

// spoken is the language now, nil for English. Work on other goroutines reads it too.
var spoken atomic.Pointer[language]

func init() { archive.Say, archive.Dated, notesnook.Say = sayf, dated, sayf }

func speaking() string {
	if l := spoken.Load(); l != nil {
		return l.tag
	}
	return ""
}

// useLanguage has all texts from now on in a language: "id", else English.
func useLanguage(tag string) {
	if tag != "id" {
		spoken.Store(nil)
		return
	}
	l := &language{tag: tag, months: [12]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}}
	if err := json.Unmarshal(indonesian, &l.texts); err != nil {
		panic(err) // a test reads it
	}
	spoken.Store(l)
}

// say is an English text of the app in the language of the user. TestLanguage finds every text given to it, so it must be a text in quotes, a constant, or one marked by later.
func say(text string) string {
	if l := spoken.Load(); l != nil {
		if t := l.texts[text]; t != "" {
			return t
		}
	}
	return text
}

// sayAs is say for a word that means two things in English.
func sayAs(meaning, text string) string {
	if t := say(meaning + "|" + text); t != meaning+"|"+text {
		return t
	}
	return text
}

// sayf is say for a text with places for values, which another language may put in another order.
func sayf(format string, values ...any) string { return fmt.Sprintf(say(format), values...) }

// later marks a text that say gets when it shows, as in a list made before the language is known.
func later(text string) string { return text }

// translated are choices in the language of the user.
func translated[T comparable](of []choice[T]) []choice[T] {
	out := make([]choice[T], len(of))
	for i, c := range of {
		out[i] = choice[T]{c.value, say(c.label)}
	}
	return out
}

// dated writes a time as time.Format does, with the months of the user's language.
func dated(at time.Time, layout string) string {
	l := spoken.Load()
	if l == nil {
		return at.Format(layout)
	}
	month := l.months[at.Month()-1]
	short := []rune(month)[:3]
	text := at.Format(strings.NewReplacer("January", "\x01", "Jan", "\x02").Replace(layout))
	return strings.NewReplacer("\x01", month, "\x02", string(short)).Replace(text)
}

// languages to choose from, each by its own name.
var languages = []choice[string]{{"", later("Same as Windows")}, {"en", "English"}, {"id", "Bahasa Indonesia"}}

// tongue is the language that the preferences and Windows make.
func (p prefs) tongue(windows string) string {
	if p.Language != "" {
		return p.Language
	}
	if base, _, _ := strings.Cut(windows, "-"); base == "id" || base == "in" {
		return "id"
	}
	return "en"
}

// followLanguage builds the window again in another language when the user chooses one. What was typed is saved first; if that fails, the window stays as it is.
func (s *state) followLanguage() {
	tag := core.NewMemo(s.app, func() string { return s.prefs.Get().tongue(s.app.Env().Locale()) })
	useLanguage(tag.Get())
	was := tag.Get()
	s.app.Effect(func() {
		now := tag.Get()
		s.app.Untrack(func() {
			if now == was {
				return
			}
			if s.flush(); s.saveErr.GetUntracked() != "" {
				return
			}
			was = now
			useLanguage(now)
			if s.vault != nil {
				if s.draft != nil {
					s.edit(s.draft.note, s.draft.kept, false)
				}
				s.refresh()
				switch {
				case s.server.GetUntracked() == "":
					s.status.Set(say("On this device only"))
				case s.gone.GetUntracked():
					s.status.Set(say("Sync is paused: the account was deleted from the server."))
				case s.restored.GetUntracked():
					s.status.Set(say("Sync is paused: the server was put back to a backup."))
				case !s.signedOut.GetUntracked():
					s.sync() // says anew when it was
				}
			}
			s.problem.Set("")
			s.notice.Set("")
			s.told.Update(func(n int) int { return n + 1 })
		})
	})
}
