//go:build !js

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSolidMenus finds menus and lists in the code that would let what is behind the window shine through where they reach past its edge: in the light theme over a dark desktop their last items could not be read.
func TestSolidMenus(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	calls := func(e ast.Expr, name string) bool {
		c, ok := e.(*ast.CallExpr)
		if !ok {
			return false
		}
		id, ok := c.Fun.(*ast.Ident)
		return ok && id.Name == name
	}
	found := 0
	set := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(set, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			if assign, ok := n.(*ast.AssignStmt); ok && len(assign.Lhs) == len(assign.Rhs) {
				for i, to := range assign.Lhs {
					if sel, ok := to.(*ast.SelectorExpr); ok && sel.Sel.Name == "Menu" && !calls(assign.Rhs[i], "solid") {
						t.Errorf("%s: the menu has no solid background", set.Position(assign.Pos()))
					}
				}
			}
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			kind := lit.Type
			if of, ok := kind.(*ast.IndexExpr); ok {
				kind = of.X
			}
			sel, ok := kind.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "ui" {
				return true
			}
			fields := map[string]ast.Expr{}
			for _, e := range lit.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					fields[kv.Key.(*ast.Ident).Name] = kv.Value
				}
			}
			fine := true
			switch sel.Sel.Name {
			case "Menu", "ContextMenu", "Submenu":
				found++
				fine = calls(fields["Children"], "solid")
			case "SidebarItem":
				fine = fields["Menu"] == nil || calls(fields["Menu"], "solid")
			case "Select":
				found++
				id, ok := fields["PopupStyle"].(*ast.Ident)
				fine = ok && id.Name == "solidPopup"
			}
			if !fine {
				t.Errorf("%s: the ui.%s has no solid background", set.Position(lit.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
	if found < 10 {
		t.Errorf("only %d menus were found", found)
	}
}

// TestMenuBackground looks whether that background lies under all items of a menu.
func TestMenuBackground(t *testing.T) {
	app, _, _, _, _ := signedIn(t)
	app.Press("text:Plans")
	app.WaitFor("id:editor", patience)
	for _, menu := range []string{"id:note-menu", "id:block-menu", "id:insert-menu"} {
		app.Press(menu)
		app.WaitFor("role:menuitem >> nth=0", patience)
		app.Advance(patience / 10)
		backs := app.Query("id:menu-back")
		if len(backs) != 1 {
			t.Fatalf("%s has %d backgrounds", menu, len(backs))
		}
		back := backs[0].Bounds()
		for _, item := range app.Query("role:menuitem") {
			b := item.Bounds()
			if b.Origin.X < back.Origin.X || b.Origin.Y < back.Origin.Y || b.Origin.X+b.Size.Width > back.Origin.X+back.Size.Width || b.Origin.Y+b.Size.Height > back.Origin.Y+back.Size.Height {
				t.Errorf("%s: an item at %v lies outside of the background at %v", menu, b, back)
			}
		}
		app.Key("escape")
		app.WaitForGone("id:menu-back", patience)
	}
}

// TestAlignKeys presses the keys the menu shows for a line's place. The one for the left also closed locked notes, which took it.
func TestAlignKeys(t *testing.T) {
	app, s, _, _, _ := signedIn(t)
	app.Press("text:Plans")
	app.WaitFor("id:editor", patience)
	app.Post(func() { s.draft.session.Focus() })
	app.Advance(time.Second)
	for _, c := range []struct{ key, want string }{{"mod+shift+r", "right"}, {"mod+shift+l", "left"}, {"mod+shift+e", "center"}} {
		app.Key(c.key)
		app.Advance(time.Second)
		if at := ask(app, func() string { return s.draft.session.State().Selection.FromPos().Parent().AttrStr("textAlign") }); at != c.want {
			t.Errorf("after %s the text is at %q", c.key, at)
		}
	}
}
