package notedoc

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// Block is a kind of block, as the user chooses it.
type Block string

const (
	Paragraph   Block = "paragraph"
	Heading1    Block = "heading1"
	Heading2    Block = "heading2"
	Heading3    Block = "heading3"
	Heading4    Block = "heading4"
	Heading5    Block = "heading5"
	Heading6    Block = "heading6"
	BulletList  Block = "bulletList"
	OrderedList Block = "orderedList"
	TaskList    Block = "taskList"
	Quote       Block = "blockquote"
	CodeBlock   Block = "codeBlock"
	// These are only ever current.
	Attachment Block = "image"
	Divider    Block = "horizontalRule"
	Summary    Block = "detailsSummary"
)

// Headings are the headings by their level.
var Headings = []Block{Heading1, Heading2, Heading3, Heading4, Heading5, Heading6}

type (
	state       = richeditor.State
	transaction = richeditor.Transaction
	command     = richeditor.Command
)

func isList(name string) bool {
	return name == string(BulletList) || name == string(OrderedList) || name == string(TaskList)
}

// itemOf is the type of a list's items.
func itemOf(s *state, list string) *richeditor.NodeType {
	if list == string(TaskList) {
		return s.Schema.Nodes["taskItem"]
	}
	return s.Schema.Nodes["listItem"]
}

// container is the depth and name of the nearest list or quote around r, in the same cell and section. The depth is 0 when there is none.
func container(r *richeditor.ResolvedPos) (int, string) {
	for d := r.Depth - 1; d > 0; d-- {
		switch name := r.Node(d).Type.Name; {
		case isList(name) || name == string(Quote):
			return d, name
		case name == "tableCell" || name == "tableHeader" || name == "details":
			return 0, ""
		}
	}
	return 0, ""
}

// Current is the kind of the block the selection starts in.
func Current(s *state) Block {
	if sel, ok := s.Selection.(*richeditor.NodeSelection); ok && sel.Node.IsBlock() && sel.Node.IsLeaf() {
		return Block(sel.Node.Type.Name)
	}
	r := s.Selection.FromPos()
	switch n := r.Parent(); n.Type.Name {
	case "heading":
		return Headings[min(max(int(n.AttrNum("level")), 1), 6)-1]
	case string(CodeBlock), string(Summary):
		return Block(n.Type.Name)
	}
	if _, name := container(r); name != "" {
		return Block(name)
	}
	return Paragraph
}

// Turn makes the selected blocks blocks of kind b.
func Turn(b Block) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if _, ok := s.Selection.(*richeditor.NodeSelection); ok || Current(s) == Summary {
			return false
		}
		switch {
		case b == CodeBlock:
			return richeditor.Chain(exit(s, isList), toCode)(s, dispatch)
		case b == Paragraph:
			everything := func(string) bool { return true }
			return richeditor.Chain(fromCode(false), exit(s, everything), optional(richeditor.SetBlockType(s.Schema.Nodes["paragraph"], nil)))(s, dispatch)
		case isList(string(b)):
			if at, name := container(s.Selection.FromPos()); isList(name) {
				return convertList(at, b)(s, dispatch)
			}
			return richeditor.Chain(fromCode(true), optional(richeditor.SetBlockType(s.Schema.Nodes["paragraph"], nil)), richeditor.WrapInList(s.Schema.Nodes[string(b)], nil))(s, dispatch)
		case b == Quote:
			return richeditor.Chain(fromCode(true), wrapQuote)(s, dispatch)
		}
		level := slices.Index(Headings, b) + 1
		if level == 0 {
			return false
		}
		return richeditor.Chain(fromCode(false), exit(s, isList), richeditor.SetBlockType(s.Schema.Nodes["heading"], richeditor.Attrs{"level": level}))(s, dispatch)
	}
}

// Toggle is Turn, or back when the block is of kind b already.
func Toggle(b Block) command {
	return func(s *state, dispatch func(*transaction)) bool {
		switch {
		case Current(s) != b:
			return Turn(b)(s, dispatch)
		case isList(string(b)):
			return richeditor.LiftListItem(itemOf(s, string(b)))(s, dispatch)
		case b == Quote:
			return richeditor.Lift(s, dispatch)
		}
		return Turn(Paragraph)(s, dispatch)
	}
}

// optional runs c where it applies.
func optional(c command) command {
	return func(s *state, dispatch func(*transaction)) bool {
		c(s, dispatch)
		return true
	}
}

// exit takes the selection out of the lists and quotes around it that leave accepts, up to the first it does not.
func exit(s *state, leave func(name string) bool) command {
	one := func(s *state, dispatch func(*transaction)) bool {
		_, name := container(s.Selection.FromPos())
		switch {
		case name == "" || !leave(name):
		case isList(name):
			richeditor.LiftListItem(itemOf(s, name))(s, dispatch)
		default:
			richeditor.Lift(s, dispatch)
		}
		return true
	}
	return richeditor.Chain(slices.Repeat([]command{one}, s.Selection.FromPos().Depth)...)
}

// convertList turns the list at a depth into one of kind b, item by item.
func convertList(depth int, b Block) command {
	return func(s *state, dispatch func(*transaction)) bool {
		r := s.Selection.FromPos()
		list := r.Node(depth)
		if list.Type.Name == string(b) {
			return false
		}
		if dispatch == nil {
			return true
		}
		items := make([]*richeditor.Node, list.ChildCount())
		for i := range items {
			items[i] = itemOf(s, string(b)).Create(nil, list.Child(i).Content, nil)
		}
		tr := s.Tr()
		mark := s.Selection.Bookmark()
		tr.ReplaceWith(r.Before(depth), r.After(depth), s.Schema.Nodes[string(b)].Create(nil, richeditor.FragmentFrom(items...), nil))
		tr.SetSelection(mark.Resolve(tr.Doc)) // every position is the same
		dispatch(tr.ScrollIntoView())
		return true
	}
}

// wrapQuote quotes the selected blocks, the whole list when an item cannot hold the quote.
func wrapQuote(s *state, dispatch func(*transaction)) bool {
	rng := s.Selection.FromPos().BlockRange(s.Selection.ToPos(), nil)
	if rng == nil {
		return false
	}
	for d := rng.Depth; d >= 0; d-- {
		at := &richeditor.NodeRange{From: rng.From, To: rng.To, Depth: d}
		if wrap := richeditor.FindWrapping(at, s.Schema.Nodes[string(Quote)], nil, nil); wrap != nil {
			if dispatch != nil {
				dispatch(s.Tr().Wrap(at, wrap).ScrollIntoView())
			}
			return true
		}
		if !isList(at.Parent().Type.Name) && !strings.HasSuffix(at.Parent().Type.Name, "Item") {
			return false
		}
	}
	return false
}

// toCode makes the selected blocks one code block, a line for each. Blocks that hold more than text stay, so that nothing is lost.
func toCode(s *state, dispatch func(*transaction)) bool {
	from, to := s.Selection.FromPos(), s.Selection.ToPos()
	rng := from.BlockRange(to, nil)
	if rng == nil {
		return false
	}
	var lines []string
	for i := rng.StartIndex(); i < rng.EndIndex(); i++ {
		n := rng.Parent().Child(i)
		if !n.IsTextblock() || n.Type.Name == string(Summary) {
			return false
		}
		for _, c := range n.Content.Content {
			if !c.IsText() && c.Type.Name != "hardBreak" {
				return false
			}
		}
		lines = append(lines, n.TextBetween(0, n.Content.Size, "\n", "\n"))
	}
	code := s.Schema.Nodes[string(CodeBlock)]
	if !rng.Parent().CanReplaceWith(rng.StartIndex(), rng.EndIndex(), code, nil) {
		return false
	}
	if dispatch != nil {
		var kids []*richeditor.Node
		if text := strings.Join(lines, "\n"); text != "" {
			kids = append(kids, s.Schema.Text(text))
		}
		tr := s.Tr().ReplaceWith(rng.Start(), rng.End(), code.Create(nil, richeditor.FragmentFrom(kids...), nil))
		// Two positions between blocks become one line break.
		place := func(r *richeditor.ResolvedPos) int { return r.Pos - (r.Index(rng.Depth) - rng.StartIndex()) }
		tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, place(s.Selection.AnchorPos()), place(s.Selection.HeadPos())))
		dispatch(tr.ScrollIntoView())
	}
	return true
}

// fromCode makes the selected code blocks paragraphs, one for each line. With spread, the selection then holds all of them.
func fromCode(spread bool) command {
	return func(s *state, dispatch func(*transaction)) bool {
		type found struct {
			at   int
			node *richeditor.Node
		}
		var blocks []found
		s.Doc.NodesBetween(s.Selection.From(), s.Selection.To(), func(n *richeditor.Node, pos int, _ *richeditor.Node, _ int) bool {
			if n.Type.Name == string(CodeBlock) {
				blocks = append(blocks, found{pos, n})
			}
			return true
		}, 0)
		if len(blocks) == 0 || dispatch == nil {
			return true
		}
		// A line break is one position, and two between blocks.
		place := func(pos int) int {
			out := pos
			for _, b := range blocks {
				if inside := min(pos-b.at-1, b.node.Content.Size); inside > 0 {
					out += strings.Count(b.node.TextBetween(0, inside, "", ""), "\n")
				}
			}
			return out
		}
		anchor, head := place(s.Selection.Anchor()), place(s.Selection.Head())
		tr := s.Tr()
		lines := 0
		for _, b := range slices.Backward(blocks) {
			var kids []*richeditor.Node
			for line := range strings.SplitSeq(b.node.TextContent(), "\n") {
				var text []*richeditor.Node
				if line != "" {
					text = append(text, s.Schema.Text(line))
				}
				kids = append(kids, s.Schema.Nodes["paragraph"].Create(nil, richeditor.FragmentFrom(text...), nil))
			}
			lines += len(kids)
			tr.ReplaceWith(b.at, b.at+b.node.NodeSize(), kids...)
		}
		if last := blocks[len(blocks)-1]; spread && lines > 1 {
			anchor, head = blocks[0].at+1, place(last.at+1+last.node.Content.Size)
		}
		tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, anchor, head))
		dispatch(tr.ScrollIntoView())
		return true
	}
}

// InsertDivider puts a line after the block the caret is in, or in place of an empty one, and the caret in a paragraph after it.
func InsertDivider(s *state, dispatch func(*transaction)) bool {
	line := s.Schema.Nodes[string(Divider)].Create(nil, nil, nil)
	return insertBlocks(s, dispatch, 1, line, s.Schema.Nodes["paragraph"].Create(nil, nil, nil))
}

// InsertTable puts in a table of three rows, the first a header, and three columns, with the caret in its first cell. A table goes in no other.
func InsertTable(s *state, dispatch func(*transaction)) bool {
	if richeditor.IsActive(s, "table", nil) {
		return false
	}
	row := func(cell string) *richeditor.Node {
		var cells []*richeditor.Node
		for range 3 {
			cells = append(cells, s.Schema.Nodes[cell].Create(nil, richeditor.FragmentFrom(s.Schema.Nodes["paragraph"].Create(nil, nil, nil)), nil))
		}
		return s.Schema.Nodes["tableRow"].Create(nil, richeditor.FragmentFrom(cells...), nil)
	}
	return insertBlocks(s, dispatch, 0, s.Schema.Nodes["table"].Create(nil, richeditor.FragmentFrom(row("tableHeader"), row("tableCell"), row("tableCell")), nil))
}

// InsertFiles puts in pictures and files, which the document keeps as images, and the caret on an empty line after them: typing over a selected picture would replace it.
func InsertFiles(files ...richeditor.Attrs) richeditor.Command {
	return func(s *state, dispatch func(*transaction)) bool {
		if len(files) == 0 {
			return false
		}
		var nodes []*richeditor.Node
		for _, attrs := range files {
			nodes = append(nodes, s.Schema.Nodes["image"].Create(attrs, nil, nil))
		}
		nodes = append(nodes, s.Schema.Nodes["paragraph"].Create(nil, nil, nil))
		if insertBlocks(s, dispatch, len(files), nodes...) {
			return true
		}
		// With the whole note selected, they go to its end.
		if dispatch != nil {
			tr := s.Tr().Insert(s.Doc.Content.Size, nodes...)
			if tr.Err != nil {
				return false
			}
			dispatch(tr.SetSelection(richeditor.SelectionAtEnd(tr.Doc)).ScrollIntoView())
		}
		return true
	}
}

// InsertDetails puts the selected blocks in a section that folds, or makes an empty one. The caret goes to its title.
func InsertDetails(s *state, dispatch func(*transaction)) bool {
	make := func(content *richeditor.Fragment) *richeditor.Node {
		return s.Schema.Nodes["details"].Create(nil, richeditor.FragmentFrom(s.Schema.Nodes["detailsSummary"].Create(nil, nil, nil), s.Schema.Nodes["detailsContent"].Create(nil, content, nil)), nil)
	}
	if !s.Selection.Empty() {
		rng := s.Selection.FromPos().BlockRange(s.Selection.ToPos(), nil)
		if rng == nil {
			return false
		}
		content := rng.Parent().Content.CutByIndex(rng.StartIndex(), rng.EndIndex())
		if !s.Schema.Nodes["detailsContent"].ValidContent(content) || !rng.Parent().CanReplaceWith(rng.StartIndex(), rng.EndIndex(), s.Schema.Nodes["details"], nil) {
			return false
		}
		if dispatch != nil {
			tr := s.Tr().ReplaceWith(rng.Start(), rng.End(), make(content))
			dispatch(tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, rng.Start()+2, rng.Start()+2)).ScrollIntoView())
		}
		return true
	}
	return insertBlocks(s, dispatch, 0, make(richeditor.FragmentFrom(s.Schema.Nodes["paragraph"].Create(nil, nil, nil))))
}

// insertBlocks puts nodes after the block the selection ends in, or in its place when it is an empty paragraph, and the caret in the first text from node number caret on.
func insertBlocks(s *state, dispatch func(*transaction), caret int, nodes ...*richeditor.Node) bool {
	r := s.Selection.ToPos()
	if r.Depth == 0 {
		if _, ok := s.Selection.(*richeditor.NodeSelection); !ok {
			return false
		}
	}
	at, end := r.Pos, r.Pos
	fits := func(d, from, to int) bool {
		return r.Node(d).CanReplace(from, to, richeditor.FragmentFrom(nodes...), 0, len(nodes))
	}
	if n := r.Parent(); r.Depth > 0 {
		d := r.Depth
		if n.Type.Name == "paragraph" && n.Content.Size == 0 && fits(d-1, r.Index(d-1), r.Index(d-1)+1) {
			at, end = r.Before(d), r.After(d)
		} else {
			for d > 0 && !fits(d-1, r.Index(d-1)+1, r.Index(d-1)+1) {
				d--
			}
			if d == 0 {
				return false
			}
			at, end = r.After(d), r.After(d)
		}
	}
	if dispatch != nil {
		tr := s.Tr().ReplaceWith(at, end, nodes...)
		if tr.Err != nil {
			return false
		}
		for _, n := range nodes[:caret] {
			at += n.NodeSize()
		}
		dispatch(tr.SetSelection(richeditor.SelectionNear(tr.Doc.Resolve(at+1), 1)).ScrollIntoView())
	}
	return true
}

// InDetails says the selection is in a section that folds.
func InDetails(s *state) bool { return detailsAt(s) > 0 }

func detailsAt(s *state) int {
	r := s.Selection.FromPos()
	for d := r.Depth; d > 0; d-- {
		if r.Node(d).Type.Name == "details" {
			return d
		}
	}
	return 0
}

// RemoveDetails takes a section away and leaves what it holds, its title as a paragraph.
func RemoveDetails(s *state, dispatch func(*transaction)) bool {
	d := detailsAt(s)
	if d == 0 {
		return false
	}
	if dispatch != nil {
		r := s.Selection.FromPos()
		n := r.Node(d)
		var kids []*richeditor.Node
		if title := n.Child(0); title.Content.Size > 0 {
			kids = append(kids, s.Schema.Nodes["paragraph"].Create(nil, title.Content, nil))
		}
		kids = append(kids, n.Child(1).Content.Content...)
		at := r.Before(d)
		tr := s.Tr().ReplaceWith(at, r.After(d), kids...)
		if tr.Err != nil {
			return false
		}
		dispatch(tr.SetSelection(richeditor.SelectionNear(tr.Doc.Resolve(at+1), 1)).ScrollIntoView())
	}
	return true
}
