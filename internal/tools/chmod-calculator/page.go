package chmodcalculator

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/chmodtool"
)

// classes are the rows of the permission grid, with the letter chmod uses.
var classes = []struct{ key, label string }{
	{"u", "Owner"},
	{"g", "Group"},
	{"o", "Public"},
}

// permissions are the columns of the grid.
var permissions = []struct{ key, label string }{
	{"r", "Read"},
	{"w", "Write"},
	{"x", "Execute"},
}

// box is a checkbox that is named for assistive technology by the row and
// the column it sits in.
func box(id, name string) g.Node {
	return h.Label(h.Class("checkbox-row"),
		h.Input(h.Type("checkbox"), h.ID(id)),
		h.Span(h.Class("sr-only"), g.Text(name)),
	)
}

func grid() g.Node {
	head := []g.Node{h.Th(h.Scope("col"), g.Text("Who"))}
	for _, p := range permissions {
		head = append(head, h.Th(h.Scope("col"), g.Text(p.label)))
	}
	rows := make([]g.Node, len(classes))
	for i, c := range classes {
		cells := []g.Node{h.Th(h.Scope("row"), g.Text(c.label))}
		for _, p := range permissions {
			cells = append(cells, h.Td(box("cm-"+c.key+"-"+p.key, c.label+" "+p.label)))
		}
		rows[i] = h.Tr(g.Group(cells))
	}
	return h.Div(h.Class("table-wrap"),
		h.Table(h.Class("data-table cm-grid"),
			h.Caption(h.Class("sr-only"), g.Text("Permissions of the owner, the group and everyone else")),
			h.THead(h.Tr(g.Group(head))),
			h.TBody(g.Group(rows)),
		),
	)
}

func page() g.Node {
	presetButtons := make([]g.Node, len(chmodtool.Presets))
	for i, p := range chmodtool.Presets {
		presetButtons[i] = ui.Button("cm-preset-"+p.Key, p.Octal+" "+p.Name, "secondary", h.Data("preset", p.Key))
	}
	typeOptions := []g.Node{
		h.Option(h.Value("-"), g.Text("File"), h.Selected()),
		h.Option(h.Value("d"), g.Text("Directory")),
		h.Option(h.Value("l"), g.Text("Symbolic link")),
		h.Option(h.Value("c"), g.Text("Character device")),
		h.Option(h.Value("b"), g.Text("Block device")),
		h.Option(h.Value("p"), g.Text("Named pipe")),
		h.Option(h.Value("s"), g.Text("Socket")),
	}
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Label("Permissions"),
				grid(),
				ui.Label("Special bits"),
				ui.Row(
					ui.Checkbox("cm-setuid", "Setuid (4)", false),
					ui.Checkbox("cm-setgid", "Setgid (2)", false),
					ui.Checkbox("cm-sticky", "Sticky (1)", false),
				),
				h.Div(h.Class("cm-modes"),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("cm-octal"), g.Text("Octal")),
							ui.CopyButton("cm-octal", "Copy"),
						),
						h.Input(h.Type("text"), h.ID("cm-octal"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), h.Placeholder("755 or 4755")),
					),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("cm-symbolic"), g.Text("Symbolic")),
							ui.CopyButton("cm-symbolic", "Copy"),
						),
						h.Input(h.Type("text"), h.ID("cm-symbolic"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), h.Placeholder("-rwxr-xr-x or drwxr-xr-x")),
					),
					h.Div(h.Class("field"),
						h.Label(h.For("cm-type"), g.Text("File type")),
						h.Select(h.ID("cm-type"), g.Group(typeOptions)),
					),
				),
				ui.Status("cm-status"),
				h.Div(h.Class("field"),
					h.Span(h.Class("cm-label"), g.Text("Common modes")),
					ui.Row(g.Group(presetButtons)),
					h.P(h.ID("cm-preset-note"), h.Class("hint"), h.Role("status")),
				),
				h.Ul(h.ID("cm-warnings"), h.Class("cm-warnings"), h.Aria("label", "Warnings about this mode"), ui.Hidden()),
			),
			ui.Panel(
				ui.Label("Command"),
				h.Div(h.Class("cm-modes"),
					h.Div(h.Class("field"),
						h.Label(h.For("cm-path"), g.Text("File or directory")),
						h.Input(h.Type("text"), h.ID("cm-path"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), h.Placeholder("file"), h.Value("file")),
					),
					ui.Checkbox("cm-recursive", "Apply to everything inside (-R)", false),
				),
				h.Ul(h.ID("cm-commands"), h.Class("cm-commands")),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("What it means"),
				h.Dl(h.ID("cm-describe"), h.Class("spec")),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your modes are handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Modes are converted by a script in your browser. Nothing is sent, and no file is touched: the tool only writes the command for you to run.")),
					h.Li(g.Text("Read, write and execute are worth 4, 2 and 1; add them up for each of owner, group and public. The special bits add a leading digit: setuid 4, setgid 2, sticky 1.")),
					h.Li(g.Text("A lower-case s or t in a symbolic mode means the special bit and execute are both set; an upper-case S or T means the special bit without execute.")),
					h.Li(g.Text("The umask shown is the one that makes new directories take this mode. New files start without execute, so they get the same mode without x.")),
				),
			),
		},
	)
}
