package spell

import (
	"slices"
	"testing"
	"time"
)

func TestChecker(t *testing.T) {
	c := New()
	all, err := c.Languages()
	if err != nil {
		t.Skip(err)
	}
	has := func(tag string) bool {
		return slices.ContainsFunc(all, func(l Language) bool { return l.Tag == tag && l.Name != "" })
	}
	if !has("en-US") {
		t.Skip("Windows has no English here")
	}
	words := []string{"receive", "recieve", "don't", "House", "hous"}
	wrong, err := c.Wrong([]string{"en-US"}, words)
	if err != nil || !slices.Equal(wrong, []string{"recieve", "hous"}) {
		t.Errorf("wrong are %q, %v", wrong, err)
	}
	if to, err := c.Suggest([]string{"en-US"}, "recieve"); err != nil || !slices.Contains(to, "receive") {
		t.Errorf("suggested are %q, %v", to, err)
	}
	if wrong, err := c.Wrong([]string{"xx-XX"}, words); err != nil || len(wrong) != 0 {
		t.Errorf("in a language that there is not, wrong are %q, %v", wrong, err)
	}
	if !has("id-ID") {
		t.Skip("Windows has no Indonesian here")
	}
	wrong, err = c.Wrong([]string{"id-ID", "en-US"}, []string{"catatan", "mengerjakan", "receive", "catattan"})
	if err != nil || !slices.Equal(wrong, []string{"catattan"}) {
		t.Errorf("in two languages, wrong are %q, %v", wrong, err)
	}
	many := make([]string, 3000)
	for i := range many {
		many[i] = "word" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676))
	}
	start := time.Now()
	if _, err := c.Wrong([]string{"id-ID", "en-US"}, many); err != nil {
		t.Error(err)
	}
	t.Logf("%d words took %v", len(many), time.Since(start))
}

func TestMix(t *testing.T) {
	if got := mix([][]string{{"a", "b", "c"}, {"a", "d"}, nil}, 3); !slices.Equal(got, []string{"a", "b", "d"}) {
		t.Errorf("mixed are %q", got)
	}
}
