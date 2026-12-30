package spell

import (
	"slices"
	"testing"
)

func TestMark(t *testing.T) {
	all := []Language{{Tag: "en-AU"}, {Tag: "en-US"}, {Tag: "id-ID"}, {Tag: "nl-NL"}}
	mark(all, []string{"en-US", "id", "xx"})
	var got []string
	for _, l := range all {
		if l.Usual {
			got = append(got, l.Tag)
		}
	}
	if !slices.Equal(got, []string{"en-US", "id-ID"}) {
		t.Errorf("the user's are %q", got)
	}
}
