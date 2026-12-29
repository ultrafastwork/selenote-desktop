package main

import (
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const texField = "id:formula-tex"

// TestFormula writes a formula with the toolbar, as typed text and with its key, and changes it by a press and from the keyboard.
func TestFormula(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Math", "a", paragraph("a")
		save(t, v, n)
	})
	app.Press("text:Math")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.Key("end")
	app.Type(textbox, " ")
	choose(app, "insert-menu", "cmd-formula")
	app.WaitFor(texField, patience)
	app.Press("id:save-formula")
	if !hasText(app, "Write a formula first.") {
		t.Error("an empty formula is taken")
	}
	app.Type(texField, `\nonesuch{x}`)
	app.Advance(time.Second)
	if got := app.Find("id:formula-error").Text; got != `Not understood: \nonesuch` {
		t.Errorf("a mistake shows as %q", got)
	}
	app.Clear(texField)
	app.Type(texField, `\frac{1}{2}`)
	app.Advance(time.Second)
	if app.Exists("id:formula-error") {
		t.Error("a good formula shows as a mistake")
	}
	app.Press("id:save-formula")
	app.WaitForGone(texField, patience)
	app.WaitFor("id:formula", patience)
	app.Type(textbox, " and $x^2$")
	app.Advance(time.Second)
	if got := len(app.Query("id:formula")); got != 2 {
		t.Fatalf("%d formulas show, want 2", got)
	}

	app.Press("id:formula >> nth=1")
	app.WaitFor(texField, patience)
	if got := app.Find(texField).Text; got != "x^2" {
		t.Errorf("the pressed formula opens as %q", got)
	}
	app.Press("id:formula-block")
	app.Press("id:save-formula")
	app.WaitForGone(texField, patience)
	app.Advance(time.Second)

	app.Press("id:formula >> nth=0")
	app.WaitFor(texField, patience)
	app.Press("id:remove-formula")
	app.WaitForGone(texField, patience)
	app.Type(textbox, "b")
	app.Key("mod+shift+m")
	app.WaitFor(texField, patience)
	app.Type(texField, "y")
	app.Key("enter")
	app.WaitForGone(texField, patience)
	app.Advance(2 * time.Second)
	v := reopen(t, app, path)
	defer v.Close()
	n := v.Notes("")[0]
	want := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a b"},{"type":"formula","attrs":{"tex":"y"}},{"type":"text","text":" and "}]},{"type":"formulaBlock","attrs":{"tex":"x^2"}},{"type":"paragraph"}]}`
	if !same(t, n.Doc, want) {
		t.Errorf("the note is\n%s\nwant\n%s", n.Doc, want)
	}
	if len(v.Notes("x^2")) != 1 {
		t.Error("a note is not found by its formula")
	}
}

// TestFormulaReadOnly shows formulas in a note that cannot be changed, and does not open them.
func TestFormulaReadOnly(t *testing.T) {
	app, _ := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Doc = "Math", `{"type":"doc","content":[{"type":"formulaBlock","attrs":{"tex":"x^2"}}]}`
		save(t, v, n)
		if err := v.Protect(true, n.ID); err != nil {
			t.Fatal(err)
		}
	})
	app.Press("text:Math")
	app.WaitFor("id:formula", patience)
	app.Press("id:formula")
	app.Advance(time.Second)
	if app.Exists(texField) {
		t.Error("the formula of a read-only note can be changed")
	}
}
