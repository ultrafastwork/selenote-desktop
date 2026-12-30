package vault

import (
	"encoding/json"
	"slices"
	"time"
)

// A note's reminder and the day it goes to the trash are items beside it, as in flags.go. An item's Title is what it says, as JSON, for sameWords compares titles; Pinned says that it counts.
const (
	kindReminder = "reminder"
	kindExpires  = "expires"
)

// Repeats are how often a reminder can come back, "" for once.
var Repeats = []string{"", "daily", "weekly", "monthly", "yearly"}

// Reminder is when a note asks for attention. The zero value is none.
type Reminder struct {
	At    time.Time `json:"at"`
	Every string    `json:"every,omitempty"`
	// Done is the last time that the user has dealt with.
	Done time.Time `json:"done,omitzero"`
}

func (r Reminder) IsZero() bool { return r.At.IsZero() }

// nth is the time after n repeats, by the clock of loc. A month without the day has it on its last.
func (r Reminder) nth(n int, loc *time.Location) time.Time {
	at := r.At.In(loc)
	months := n
	switch r.Every {
	case "daily":
		return at.AddDate(0, 0, n)
	case "weekly":
		return at.AddDate(0, 0, 7*n)
	case "yearly":
		months = 12 * n
	case "monthly":
	default:
		return at
	}
	first := time.Date(at.Year(), at.Month()+time.Month(months), 1, at.Hour(), at.Minute(), at.Second(), 0, loc)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(at.Day(), last)-1)
}

// around returns the last time up to now and the first after it, zero where there is none.
func (r Reminder) around(now time.Time) (last, next time.Time) {
	if r.IsZero() {
		return last, next
	}
	if now.Before(r.At) {
		return last, r.nth(0, now.Location())
	}
	days := map[string]int{"daily": 1, "weekly": 7, "monthly": 31, "yearly": 366}[r.Every]
	if days == 0 {
		return r.nth(0, now.Location()), next
	}
	n := max(0, int(now.Sub(r.At).Hours()/24)/days-1) // never too many
	for !r.nth(n+1, now.Location()).After(now) {
		n++
	}
	return r.nth(n, now.Location()), r.nth(n+1, now.Location())
}

// Next is the first time after now, zero if there is none.
func (r Reminder) Next(now time.Time) time.Time {
	_, next := r.around(now)
	return next
}

// Due is the last time up to now, zero if there is none or the user has dealt with it.
func (r Reminder) Due(now time.Time) time.Time {
	if last, _ := r.around(now); last.After(r.Done) {
		return last
	}
	return time.Time{}
}

// Dealt is r after the user has dealt with what is due: nothing for one that does not repeat.
func (r Reminder) Dealt(now time.Time) Reminder {
	if r.Every == "" {
		return Reminder{}
	}
	r.Done = now.UTC().Truncate(time.Second)
	return r
}

func sane(at time.Time) bool { return !at.IsZero() && at.Year() > 0 && at.Year() < 9999 }

// write is what an item says of r, "" for none.
func (r Reminder) write() string {
	if !sane(r.At) || !slices.Contains(Repeats, r.Every) {
		return ""
	}
	r.At, r.Done = r.At.UTC().Truncate(time.Second), r.Done.UTC().Truncate(time.Second)
	text, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return string(text)
}

func readReminder(text string) Reminder {
	var r Reminder
	if text == "" || json.Unmarshal([]byte(text), &r) != nil || !sane(r.At) || !slices.Contains(Repeats, r.Every) {
		return Reminder{} // a later version may know more
	}
	return r
}

// said is what the first item of a kind that counts says of a note. The caller holds mu.
func (v *Vault) said(kind, note string) string {
	for _, id := range v.flagItems(kind, note) {
		if n := v.notes[id].note; n.Pinned {
			return n.Title
		}
	}
	return ""
}

// Remind gives notes a reminder, or takes it away if r is zero.
func (v *Vault) Remind(r Reminder, notes ...string) error {
	text := r.write()
	return v.setFlag(kindReminder, text != "", text, notes)
}

// Expire has notes go to the trash at a time, or never if it is zero. It is up to the app to put them there.
func (v *Vault) Expire(at time.Time, notes ...string) error {
	text := Reminder{At: at}.write()
	return v.setFlag(kindExpires, text != "", text, notes)
}
