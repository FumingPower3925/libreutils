package jsontypes

import (
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// --- Go -------------------------------------------------------------------------

type goGen struct {
	o        Options
	names    namer
	decls    []string
	usesTime bool
}

func tabs(n int) string { return strings.Repeat("\t", n) }

// tagKey writes a key for a struct tag: as a JSON string, without the quotes,
// and with no backtick in it, which a tag in backticks cannot hold.
func tagKey(key string) string {
	quoted := jsontree.Quote(key)
	return strings.ReplaceAll(quoted[1:len(quoted)-1], "`", `\u0060`)
}

// reserve sets a place in the output aside for a declaration that is written
// once what it needs has been declared after it.
func (g *goGen) reserve() int {
	g.decls = append(g.decls, "")
	return len(g.decls) - 1
}

// structBody writes the fields of an object, one to a line, each indented
// one tab deeper than depth.
func (g *goGen) structBody(s *shape, depth int) string {
	type line struct{ name, typ, tag string }
	taken := map[string]bool{}
	var lines []line
	for _, f := range s.fields {
		name := fieldName(f.key, taken)
		typ := g.expr(f.shape, f.key, depth+1, f.optional(s))
		opts := ""
		if g.o.OmitEmpty && (f.optional(s) || f.shape.nulls > 0) {
			opts = ",omitempty"
		}
		lines = append(lines, line{name, typ, "`json:\"" + tagKey(f.key) + opts + "\"`"})
	}
	var b strings.Builder
	for start := 0; start < len(lines); {
		// A run of fields that take one line each, and the field that takes
		// several and ends it, is lined up in columns.
		end := start
		nameWidth, typeWidth := 0, 0
		for end < len(lines) {
			nameWidth = max(nameWidth, len(lines[end].name))
			if strings.Contains(lines[end].typ, "\n") {
				end++
				break
			}
			typeWidth = max(typeWidth, len(lines[end].typ))
			end++
		}
		for _, l := range lines[start:end] {
			row := tabs(depth+1) + l.name + strings.Repeat(" ", nameWidth-len(l.name)+1) + l.typ + " "
			if !strings.Contains(l.typ, "\n") {
				row += strings.Repeat(" ", typeWidth-len(l.typ))
			}
			b.WriteString(row + l.tag + "\n")
		}
		start = end
	}
	return b.String()
}

// expr writes the Go type of a place in the document. depth is how deeply
// the line that holds it is indented. An optional object is a pointer when
// ,omitempty is on, because omitempty leaves out a nil pointer and never a
// struct.
func (g *goGen) expr(s *shape, hint string, depth int, optional bool) string {
	kinds := s.kinds()
	if len(kinds) != 1 {
		return "any"
	}
	var typ string
	pointer := s.nulls > 0
	switch kinds[0] {
	case kindString:
		typ = "string"
		if s.format == "date-time" {
			typ = "time.Time"
			g.usesTime = true
		}
	case kindInteger:
		typ = "int"
	case kindNumber:
		typ = "float64"
	case kindBoolean:
		typ = "bool"
	case kindArray:
		pointer = false
		typ = "[]any"
		if s.elem != nil {
			typ = "[]" + g.expr(s.elem, singular(hint), depth, false)
		}
	default:
		switch {
		case len(s.fields) == 0:
			typ, pointer = "map[string]any", false
		case g.o.Inline:
			typ = "struct {\n" + g.structBody(s, depth) + tabs(depth) + "}"
			pointer = pointer || optional && g.o.OmitEmpty
		default:
			typ = g.declare(hint, s)
			pointer = pointer || optional && g.o.OmitEmpty
		}
	}
	if pointer {
		return "*" + typ
	}
	return typ
}

// declare writes an object as a type of its own and returns its name.
func (g *goGen) declare(hint string, s *shape) string {
	name := g.names.name(hint)
	g.declareAs(name, s)
	return name
}

func (g *goGen) declareAs(name string, s *shape) {
	slot := g.reserve()
	g.decls[slot] = "type " + name + " struct {\n" + g.structBody(s, 0) + "}"
}

// Go writes the inferred types as Go source: a package clause, the imports
// that are needed and one declaration for the root type, followed by the
// nested ones.
func (sh *Shape) Go(o Options) string {
	g := &goGen{o: o, names: namer{taken: map[string]bool{}, acronyms: true}}
	root := g.names.name(rootName(o.RootName, true))
	s := sh.root
	if kinds := s.kinds(); len(kinds) == 1 && kinds[0] == kindObject && len(s.fields) > 0 {
		g.declareAs(root, s)
	} else {
		slot := g.reserve()
		typ := g.expr(s, root+"Items", 0, false)
		g.decls[slot] = "type " + root + " " + typ
	}
	var b strings.Builder
	b.WriteString("package main\n\n")
	if g.usesTime {
		b.WriteString("import \"time\"\n\n")
	}
	b.WriteString(strings.Join(g.decls, "\n\n"))
	b.WriteString("\n")
	return b.String()
}

// --- TypeScript -----------------------------------------------------------------

type tsGen struct {
	o     Options
	names namer
	decls []string
}

func spaces(n int) string { return strings.Repeat("  ", n) }

func isIdentifier(key string) bool {
	if key == "" || isDigit(key[0]) {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if !isLetter(c) && !isDigit(c) && c != '_' && c != '$' {
			return false
		}
	}
	return true
}

// body writes the properties of an object, one to a line, each indented one
// level deeper than depth.
func (g *tsGen) body(s *shape, depth int) string {
	var b strings.Builder
	for _, f := range s.fields {
		key := f.key
		if !isIdentifier(key) {
			key = jsontree.Quote(key)
		}
		mark := ""
		if f.optional(s) {
			mark = "?"
		}
		b.WriteString(spaces(depth+1) + key + mark + ": " + g.expr(f.shape, f.key, depth+1) + ";\n")
	}
	return b.String()
}

// expr writes the TypeScript type of a place in the document.
func (g *tsGen) expr(s *shape, hint string, depth int) string {
	var parts []string
	for _, kind := range s.kinds() {
		switch kind {
		case kindString:
			parts = append(parts, "string")
		case kindInteger, kindNumber:
			parts = append(parts, "number")
		case kindBoolean:
			parts = append(parts, "boolean")
		case kindArray:
			elem := "unknown"
			if s.elem != nil {
				elem = g.expr(s.elem, singular(hint), depth)
			}
			if s.elem != nil && s.elem.union() {
				elem = "(" + elem + ")"
			}
			parts = append(parts, elem+"[]")
		default:
			switch {
			case len(s.fields) == 0:
				parts = append(parts, "Record<string, unknown>")
			case g.o.Inline:
				parts = append(parts, "{\n"+g.body(s, depth)+spaces(depth)+"}")
			default:
				parts = append(parts, g.declare(hint, s))
			}
		}
	}
	if s.nulls > 0 {
		parts = append(parts, "null")
	}
	if len(parts) == 0 {
		return "unknown"
	}
	return strings.Join(parts, " | ")
}

// union reports whether the type of the place is a union of several types.
func (s *shape) union() bool {
	n := len(s.kinds())
	if s.nulls > 0 {
		n++
	}
	return n > 1
}

func (g *tsGen) declare(hint string, s *shape) string {
	name := g.names.name(hint)
	g.declareAs(name, s)
	return name
}

func (g *tsGen) declareAs(name string, s *shape) {
	g.decls = append(g.decls, "")
	slot := len(g.decls) - 1
	body := g.body(s, 0)
	if g.o.Alias {
		g.decls[slot] = "export type " + name + " = {\n" + body + "};"
	} else {
		g.decls[slot] = "export interface " + name + " {\n" + body + "}"
	}
}

// TypeScript writes the inferred types as TypeScript declarations: interfaces
// or type aliases, with ? on what is not always there and | null on what can
// be null.
func (sh *Shape) TypeScript(o Options) string {
	g := &tsGen{o: o, names: namer{taken: map[string]bool{}}}
	root := g.names.name(rootName(o.RootName, false))
	s := sh.root
	if kinds := s.kinds(); len(kinds) == 1 && kinds[0] == kindObject && len(s.fields) > 0 {
		g.declareAs(root, s)
	} else {
		g.decls = append(g.decls, "")
		slot := len(g.decls) - 1
		// The elements of a root that is an array are named after it.
		g.decls[slot] = "export type " + root + " = " + g.expr(s, root+"Items", 0) + ";"
	}
	return strings.Join(g.decls, "\n\n") + "\n"
}

// --- JSON Schema ----------------------------------------------------------------

// SchemaURI names the draft of JSON Schema that Schema writes.
const SchemaURI = "https://json-schema.org/draft/2020-12/schema"

func typed(kind string) *jsontree.Value {
	v := jsontree.NewObject()
	v.Set("type", jsontree.NewString(kind))
	return v
}

func schemaKind(s *shape, kind string) *jsontree.Value {
	switch kind {
	case kindString:
		v := typed(kind)
		if s.format != "" {
			v.Set("format", jsontree.NewString(s.format))
		}
		return v
	case kindArray:
		v := typed(kind)
		items := jsontree.NewObject()
		if s.elem != nil {
			items = schemaOf(s.elem)
		}
		v.Set("items", items)
		return v
	case kindObject:
		v := typed(kind)
		if len(s.fields) == 0 {
			return v
		}
		props := jsontree.NewObject()
		required := jsontree.NewArray()
		for _, f := range s.fields {
			props.Set(f.key, schemaOf(f.shape))
			if !f.optional(s) {
				required.Items = append(required.Items, jsontree.NewString(f.key))
			}
		}
		v.Set("properties", props)
		if len(required.Items) > 0 {
			v.Set("required", required)
		}
		return v
	}
	return typed(kind)
}

// schemaOf describes a place in the document.
func schemaOf(s *shape) *jsontree.Value {
	kinds := s.kinds()
	switch {
	case len(kinds) == 0 && s.nulls > 0:
		return typed("null")
	case len(kinds) == 0:
		return jsontree.NewObject()
	case len(kinds) == 1:
		v := schemaKind(s, kinds[0])
		if s.nulls > 0 {
			v.Set("type", jsontree.NewArray(jsontree.NewString(kinds[0]), jsontree.NewString("null")))
		}
		return v
	}
	choices := jsontree.NewArray()
	for _, kind := range kinds {
		choices.Items = append(choices.Items, schemaKind(s, kind))
	}
	if s.nulls > 0 {
		choices.Items = append(choices.Items, typed("null"))
	}
	v := jsontree.NewObject()
	v.Set("anyOf", choices)
	return v
}

// Schema writes the inferred types as a JSON Schema document, draft 2020-12,
// indented by two spaces.
func (sh *Shape) Schema(o Options) string {
	body := schemaOf(sh.root)
	root := jsontree.NewObject()
	root.Set("$schema", jsontree.NewString(SchemaURI))
	root.Set("title", jsontree.NewString(rootName(o.RootName, false)))
	for _, m := range body.Members {
		root.Set(m.Key, m.Value)
	}
	var b strings.Builder
	writeSchema(&b, root, 0)
	b.WriteString("\n")
	return b.String()
}

// writeSchema writes a schema indented by two spaces, with a list of strings
// on one line.
func writeSchema(b *strings.Builder, v *jsontree.Value, level int) {
	indent := func(level int) { b.WriteString("\n" + strings.Repeat("  ", level)) }
	switch {
	case v.Kind == jsontree.Object && len(v.Members) > 0:
		b.WriteByte('{')
		for i, m := range v.Members {
			if i > 0 {
				b.WriteByte(',')
			}
			indent(level + 1)
			b.WriteString(jsontree.Quote(m.Key) + ": ")
			writeSchema(b, m.Value, level+1)
		}
		indent(level)
		b.WriteByte('}')
	case v.Kind == jsontree.Array && len(v.Items) > 0 && v.Items[0].Kind != jsontree.String:
		b.WriteByte('[')
		for i, item := range v.Items {
			if i > 0 {
				b.WriteByte(',')
			}
			indent(level + 1)
			writeSchema(b, item, level+1)
		}
		indent(level)
		b.WriteByte(']')
	case v.Kind == jsontree.Array:
		b.WriteByte('[')
		for i, item := range v.Items {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(jsontree.Write(item, ""))
		}
		b.WriteByte(']')
	default:
		b.WriteString(jsontree.Write(v, ""))
	}
}
