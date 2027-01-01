package configfmt

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// conversions read a document and write it as compact JSON, or fail with the
// message and place that are given.
var conversions = []struct {
	from, in, want, err string
}{
	{"yaml", "a: 1\nb: [1, 2, {c: d}]\nc:\n- x\n- y\nd: |\n  l1\n  l2\n\ne: >-\n  folded\n  text\n\n  para\nf: 'it''s'\ng: \"a\\tb\\u00e9\"\nh: ~\ni: 1.50\nj: 0x1f\nk: 007\nl: yes # comment\n", "{\"a\":1,\"b\":[1,2,{\"c\":\"d\"}],\"c\":[\"x\",\"y\"],\"d\":\"l1\\nl2\\n\",\"e\":\"folded text\\npara\",\"f\":\"it's\",\"g\":\"a\\tbé\",\"h\":null,\"i\":1.50,\"j\":\"0x1f\",\"k\":\"007\",\"l\":\"yes\"}\n", ""},
	{"yaml", "- a\n- - b\n  - c\n- d: 1\n  e: 2\n-\n  f: 3\n- |\n  block\n- [1,\n  2]\n", "[\"a\",[\"b\",\"c\"],{\"d\":1,\"e\":2},{\"f\":3},\"block\\n\",[1,2]]\n", ""},
	{"yaml", "---\nx: 1\n...\n", "{\"x\":1}\n", ""},
	{"yaml", "just a string", "\"just a string\"\n", ""},
	{"yaml", "\"quoted\"", "\"quoted\"\n", ""},
	{"yaml", "a:\n  b:\n    c: 1\n  d: 2\ne: 3", "{\"a\":{\"b\":{\"c\":1},\"d\":2},\"e\":3}\n", ""},
	{"yaml", "{a: 1, b: [x, y], c: {d: e}, f}", "{\"a\":1,\"b\":[\"x\",\"y\"],\"c\":{\"d\":\"e\"},\"f\":null}\n", ""},
	{"yaml", "key: value: x", "", "line 1, column 11: Mapping values are not allowed here: put a key on its own line or quote the text"},
	{"yaml", "a: &x 1\nb: *x", "", "line 1, column 4: Anchors (&) are not supported: write the value out in full"},
	{"yaml", "a: !!str 1", "", "line 1, column 4: Tags (!) are not supported: remove the tag"},
	{"yaml", "a: 1\na: 2", "", "line 2, column 1: The key \"a\" is used twice"},
	{"yaml", "a: 1\n  b: 2", "", "line 2, column 3: Unexpected indentation"},
	{"yaml", "a: 1\n b: 2\n", "", "line 2, column 2: Unexpected indentation"},
	{"yaml", "\ta: 1", "", "line 1, column 1: Tabs cannot be used to indent YAML: use spaces"},
	{"yaml", "a: \"unterminated", "", "line 1, column 4: The quoted text is not closed on this line (quoted text cannot span lines)"},
	{"yaml", "a: [1, 2", "", "line 1, column 9: Unexpected end of input, expected \",\" or \"]\""},
	{"yaml", "a: {b: 1,, c: 2}", "", "line 1, column 10: Unexpected \",\", expected a value"},
	{"yaml", "--- a\n---\nb", "", "line 2, column 1: Only one document is supported: remove everything after the first \"---\""},
	{"yaml", "a: 1\n- b", "", "line 2, column 1: Unexpected content: its indentation does not match the lines above"},
	{"yaml", "? complex\n: x", "", "line 1, column 1: Complex keys (\"? \") are not supported: write the key as a plain or quoted string"},
	{"yaml", "a: \"x\" y", "", "line 1, column 8: Unexpected \"y\" after the end of the value"},
	{"yaml", "a: |2\n  x", "", "line 1, column 5: Indentation indicators on block scalars are not supported: remove the digit"},
	{"yaml", "%YAML 1.2\n---\na: 1", "", "line 1, column 1: Directives (%) are not supported"},
	{"yaml", "a: @x", "", "line 1, column 4: \"@\" is reserved by YAML and cannot start a value: put the text in quotes"},
	{"yaml", "a:\n  - b\n  -\n  - c", "{\"a\":[\"b\",null,\"c\"]}\n", ""},
	{"yaml", "list:\n  - name: x\n    tags: [a, b]\n  - name: y\n    tags: []\n", "{\"list\":[{\"name\":\"x\",\"tags\":[\"a\",\"b\"]},{\"name\":\"y\",\"tags\":[]}]}\n", ""},
	{"yaml", "k: |+\n  a\n\n\nnext: 1", "{\"k\":\"a\\n\\n\\n\",\"next\":1}\n", ""},
	{"yaml", "k: |-\n  a\n  b\nz: 1", "{\"k\":\"a\\nb\",\"z\":1}\n", ""},
	{"yaml", "k: >\n  a\n  b\n\n  c\n   d\n  e\n", "{\"k\":\"a b\\nc\\n d\\ne\\n\"}\n", ""},
	{"yaml", "é: ü\n\"ключ\": значение", "{\"é\":\"ü\",\"ключ\":\"значение\"}\n", ""},
	{"yaml", "# only comment\n", "null\n", ""},
	{"toml", "a = 1\nb = \"x\"\n[t]\nc = [1, 2,\n 3] # c\n[t.u]\nd = { e = 1, f.g = 2 }\n[[arr]]\nn = 1\n[[arr]]\nn = 2\n[[arr.sub]]\nz = 0x1F\n", "{\"a\":1,\"b\":\"x\",\"t\":{\"c\":[1,2,3],\"u\":{\"d\":{\"e\":1,\"f\":{\"g\":2}}}},\"arr\":[{\"n\":1},{\"n\":2,\"sub\":[{\"z\":31}]}]}\n", ""},
	{"toml", "d1 = 1979-05-27T07:32:00Z\nd2 = 1979-05-27 07:32:00\nd3 = 1979-05-27\nd4 = 07:32:00.999\nf = 1_000.5e+2\nh = 0o17\nb = 0b101\ns = '''\nraw\\n\n'''\nm = \"\"\"\nhello \\\n   world\"\"\"\n", "{\"d1\":\"1979-05-27T07:32:00Z\",\"d2\":\"1979-05-27 07:32:00\",\"d3\":\"1979-05-27\",\"d4\":\"07:32:00.999\",\"f\":1000.5e+2,\"h\":15,\"b\":5,\"s\":\"raw\\\\n\\n\",\"m\":\"hello world\"}\n", ""},
	{"toml", "a = 1\na = 2", "", "line 2, column 1: The key \"a\" is defined twice"},
	{"toml", "[a]\n[a]", "", "line 2, column 2: The table \"a\" is defined twice"},
	{"toml", "a = \n", "", "line 1, column 5: Unexpected character U+000A, expected a value"},
	{"toml", "a = tom", "", "line 1, column 5: Invalid value \"tom\": text must be in quotes"},
	{"toml", "a.b = 1\n[a]\nc = 2", "", "line 2, column 2: The table \"a\" is defined twice"},
	{"toml", "[a.b]\nx = 1\n[a]\ny = 2\n", "{\"a\":{\"b\":{\"x\":1},\"y\":2}}\n", ""},
	{"toml", "a = inf", "", "line 1, column 5: \"inf\" cannot be converted: JSON has no infinity or NaN"},
	{"toml", "a = 2024-13-01", "", "line 1, column 5: Invalid date or time \"2024-13-01\""},
	{"toml", "a = { b = 1,\n c = 2 }", "", "line 1, column 13: An inline table must be written on one line"},
	{"toml", "a = [1, 2\n", "", "line 2, column 1: Unexpected end of input, expected \",\" or \"]\""},
	{"toml", "a = 01", "", "line 1, column 5: Invalid value \"01\""},
	{"toml", "x = 1 y = 2", "", "line 1, column 7: Unexpected \"y\", expected the end of the line"},
	{"toml", "a = \"\\q\"", "", "line 1, column 6: Unknown escape \"\\\\q\""},
	{"toml", "a = \"line\nbreak\"", "", "line 1, column 5: The string is not closed on this line (use \"\"\" for a string that spans lines)"},
	{"toon", "name: x\ntags[3]: a,b,c\nitems[2]{id,name}:\n  1,Ann\n  2,\"B,b\"\nnested:\n  k: v\nempty:\nlist[2]:\n  - 1\n  - a: 1\n    b: 2\n", "{\"name\":\"x\",\"tags\":[\"a\",\"b\",\"c\"],\"items\":[{\"id\":1,\"name\":\"Ann\"},{\"id\":2,\"name\":\"B,b\"}],\"nested\":{\"k\":\"v\"},\"empty\":{},\"list\":[1,{\"a\":1,\"b\":2}]}\n", ""},
	{"toon", "[2]{id,name}:\n  1,A\n  2,B\n", "[{\"id\":1,\"name\":\"A\"},{\"id\":2,\"name\":\"B\"}]\n", ""},
	{"toon", "[3]: 1,2,3", "[1,2,3]\n", ""},
	{"toon", "hello", "\"hello\"\n", ""},
	{"toon", "\"a: b\"", "\"a: b\"\n", ""},
	{"toon", "a: 1\n b: 2", "", "line 2, column 2: The indentation must be a multiple of 2 spaces"},
	{"toon", "a[2]: 1", "", "line 1, column 7: Expected 2 values, but found 1"},
	{"toon", "a[2]{x,y}:\n  1,2\n", "", "line 1, column 1: Expected 2 rows, but found 1"},
	{"toon", "a[1]{x,y}:\n  1\n", "", "line 2, column 3: Expected 2 values in this row, but found 1"},
	{"toon", "a[x]: 1", "", "line 1, column 3: Expected the number of items after \"[\""},
	{"toon", "a: \"\\q\"", "", "line 1, column 5: Unknown escape \"\\\\q\""},
	{"toon", "items[2|]: a|b", "{\"items\":[\"a\",\"b\"]}\n", ""},
	{"toon", "m[2]:\n  - [2]: 1,2\n  - [1]:\n    - x: 1\n", "{\"m\":[[1,2],[{\"x\":1}]]}\n", ""},
	{"json", "{\"a\": }", "", "line 1, column 7: Unexpected \"}\", expected a value"},
	{"json", "[1, 2, 3]", "[1,2,3]\n", ""},
	{"jsonc", "// c\n{\"a\": [1,2,], /* x */ \"b\": 2,}", "{\"a\":[1,2],\"b\":2}\n", ""},
	{"jsonl", "{\"a\":1}\n\n[1,2]\n{\"b\": }", "", "line 4, column 7: Unexpected \"}\", expected a value"},
}

func TestConversionsToJSON(t *testing.T) {
	for _, c := range conversions {
		res, err := Convert(c.in, c.from, FormatJSON, Options{})
		switch {
		case c.err != "" && (err == nil || err.Error() != c.err):
			t.Errorf("%s %q: error %v, want %q", c.from, c.in, err, c.err)
		case c.err == "" && err != nil:
			t.Errorf("%s %q: %v", c.from, c.in, err)
		case res.Output != c.want:
			t.Errorf("%s %q:\n got %q\nwant %q", c.from, c.in, res.Output, c.want)
		}
	}
}

// writings read JSON and write it in another format.
var writings = []struct {
	in, to string
	pretty bool
	want   string
	err    string
}{
	{"{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}", "yaml", true, "name: x\nmulti: |\n  a\n  b\nmulti2: |-\n  a\n  b\nmulti3: |+\n  a\n\n  b\n\nsp: \" lead\"\n\"yes\": \"yes\"\nnum: \"123\"\nlist:\n  - 1\n  - two\n  - null\n  - true\n  - k: v\n    z:\n      - 1\n      - 2\n  - - 3\n    - 4\n  - []\nempty: {}\nemptyList: []\nq: \"a: b\"\ndate: \"2024-01-01\"\nnested:\n  deep:\n    x: 1.50\n", ""},
	{"{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}", "yaml", false, "{name: x, multi: \"a\\nb\\n\", multi2: \"a\\nb\", multi3: \"a\\n\\nb\\n\\n\", sp: \" lead\", \"yes\": \"yes\", num: \"123\", list: [1, two, null, true, {k: v, z: [1, 2]}, [3, 4], []], empty: {}, emptyList: [], q: \"a: b\", date: \"2024-01-01\", nested: {deep: {x: 1.50}}}\n", ""},
	{"{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}", "toml", true, "", "line 1, column 1: TOML has no null, and \"list[2]\" is null: remove it or give it a value"},
	{"{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}", "toml", false, "", "line 1, column 1: TOML has no null, and \"list[2]\" is null: remove it or give it a value"},
	{"{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}", "toon", true, "name: x\nmulti: \"a\\nb\\n\"\nmulti2: \"a\\nb\"\nmulti3: \"a\\n\\nb\\n\\n\"\nsp: \" lead\"\nyes: yes\nnum: \"123\"\nlist[7]:\n  - 1\n  - two\n  - null\n  - true\n  - k: v\n    z[2]: 1,2\n  - [2]: 3,4\n  - [0]:\nempty:\nemptyList[0]:\nq: \"a: b\"\ndate: 2024-01-01\nnested:\n  deep:\n    x: 1.50\n", ""},
	{"{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}", "toon", false, "name: x\nmulti: \"a\\nb\\n\"\nmulti2: \"a\\nb\"\nmulti3: \"a\\n\\nb\\n\\n\"\nsp: \" lead\"\nyes: yes\nnum: \"123\"\nlist[7]:\n  - 1\n  - two\n  - null\n  - true\n  - k: v\n    z[2]: 1,2\n  - [2]: 3,4\n  - [0]:\nempty:\nemptyList[0]:\nq: \"a: b\"\ndate: 2024-01-01\nnested:\n  deep:\n    x: 1.50\n", ""},
	{"{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}", "jsonl", true, "{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}\n", ""},
	{"{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}", "jsonl", false, "{\"name\":\"x\",\"multi\":\"a\\nb\\n\",\"multi2\":\"a\\nb\",\"multi3\":\"a\\n\\nb\\n\\n\",\"sp\":\" lead\",\"yes\":\"yes\",\"num\":\"123\",\"list\":[1,\"two\",null,true,{\"k\":\"v\",\"z\":[1,2]},[3,4],[]],\"empty\":{},\"emptyList\":[],\"q\":\"a: b\",\"date\":\"2024-01-01\",\"nested\":{\"deep\":{\"x\":1.50}}}\n", ""},
	{"{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}", "yaml", true, "title: T\n\"n\": 1\npi: 3.14\n\"on\": true\ntags:\n  - a\n  - b\nowner:\n  name: \"N\"\n  dob: x\nservers:\n  - host: a\n    port: 1\n  - host: b\n    ports:\n      - 1\n      - 2\nmatrix:\n  - - 1\n    - 2\n  - - 3\nmixed:\n  - 1\n  - a: 1\nempty: {}\nempty list: []\ne é: k\nt:\n  u:\n    v: 1\n", ""},
	{"{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}", "yaml", false, "{title: T, \"n\": 1, pi: 3.14, \"on\": true, tags: [a, b], owner: {name: \"N\", dob: x}, servers: [{host: a, port: 1}, {host: b, ports: [1, 2]}], matrix: [[1, 2], [3]], mixed: [1, {a: 1}], empty: {}, empty list: [], e é: k, t: {u: {v: 1}}}\n", ""},
	{"{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}", "toml", true, "title = \"T\"\nn = 1\npi = 3.14\non = true\ntags = [\"a\", \"b\"]\nmatrix = [[1, 2], [3]]\nmixed = [1, {a = 1}]\nempty = {}\n\"empty list\" = []\n\"e é\" = \"k\"\n\n[owner]\nname = \"N\"\ndob = \"x\"\n\n[[servers]]\nhost = \"a\"\nport = 1\n\n[[servers]]\nhost = \"b\"\nports = [1, 2]\n\n[t.u]\nv = 1\n", ""},
	{"{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}", "toml", false, "title = \"T\"\nn = 1\npi = 3.14\non = true\ntags = [\"a\", \"b\"]\nowner = {name = \"N\", dob = \"x\"}\nservers = [{host = \"a\", port = 1}, {host = \"b\", ports = [1, 2]}]\nmatrix = [[1, 2], [3]]\nmixed = [1, {a = 1}]\nempty = {}\n\"empty list\" = []\n\"e é\" = \"k\"\nt = {u = {v = 1}}\n", ""},
	{"{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}", "toon", true, "title: T\nn: 1\npi: 3.14\non: true\ntags[2]: a,b\nowner:\n  name: N\n  dob: x\nservers[2]:\n  - host: a\n    port: 1\n  - host: b\n    ports[2]: 1,2\nmatrix[2]:\n  - [2]: 1,2\n  - [1]: 3\nmixed[2]:\n  - 1\n  - a: 1\nempty:\n\"empty list\"[0]:\n\"e é\": k\nt:\n  u:\n    v: 1\n", ""},
	{"{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}", "toon", false, "title: T\nn: 1\npi: 3.14\non: true\ntags[2]: a,b\nowner:\n  name: N\n  dob: x\nservers[2]:\n  - host: a\n    port: 1\n  - host: b\n    ports[2]: 1,2\nmatrix[2]:\n  - [2]: 1,2\n  - [1]: 3\nmixed[2]:\n  - 1\n  - a: 1\nempty:\n\"empty list\"[0]:\n\"e é\": k\nt:\n  u:\n    v: 1\n", ""},
	{"{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}", "jsonl", true, "{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}\n", ""},
	{"{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}", "jsonl", false, "{\"title\":\"T\",\"n\":1,\"pi\":3.14,\"on\":true,\"tags\":[\"a\",\"b\"],\"owner\":{\"name\":\"N\",\"dob\":\"x\"},\"servers\":[{\"host\":\"a\",\"port\":1},{\"host\":\"b\",\"ports\":[1,2]}],\"matrix\":[[1,2],[3]],\"mixed\":[1,{\"a\":1}],\"empty\":{},\"empty list\":[],\"e é\":\"k\",\"t\":{\"u\":{\"v\":1}}}\n", ""},
	{"[{\"id\":1,\"tags\":[\"a\"]},{\"id\":2,\"tags\":[]}]", "yaml", true, "- id: 1\n  tags:\n    - a\n- id: 2\n  tags: []\n", ""},
	{"[{\"id\":1,\"tags\":[\"a\"]},{\"id\":2,\"tags\":[]}]", "yaml", false, "[{id: 1, tags: [a]}, {id: 2, tags: []}]\n", ""},
	{"[{\"id\":1,\"tags\":[\"a\"]},{\"id\":2,\"tags\":[]}]", "toml", true, "", "line 1, column 1: TOML needs an object at the top, but this document is an array"},
	{"[{\"id\":1,\"tags\":[\"a\"]},{\"id\":2,\"tags\":[]}]", "toml", false, "", "line 1, column 1: TOML needs an object at the top, but this document is an array"},
	{"[{\"id\":1,\"tags\":[\"a\"]},{\"id\":2,\"tags\":[]}]", "toon", true, "[2]:\n  - id: 1\n    tags[1]: a\n  - id: 2\n    tags[0]:\n", ""},
	{"[{\"id\":1,\"tags\":[\"a\"]},{\"id\":2,\"tags\":[]}]", "toon", false, "[2]:\n  - id: 1\n    tags[1]: a\n  - id: 2\n    tags[0]:\n", ""},
	{"[{\"id\":1,\"tags\":[\"a\"]},{\"id\":2,\"tags\":[]}]", "jsonl", true, "{\"id\":1,\"tags\":[\"a\"]}\n{\"id\":2,\"tags\":[]}\n", ""},
	{"[{\"id\":1,\"tags\":[\"a\"]},{\"id\":2,\"tags\":[]}]", "jsonl", false, "{\"id\":1,\"tags\":[\"a\"]}\n{\"id\":2,\"tags\":[]}\n", ""},
	{"\"just text\"", "yaml", true, "just text\n", ""},
	{"\"just text\"", "yaml", false, "just text\n", ""},
	{"\"just text\"", "toml", true, "", "line 1, column 1: TOML needs an object at the top, but this document is a string"},
	{"\"just text\"", "toml", false, "", "line 1, column 1: TOML needs an object at the top, but this document is a string"},
	{"\"just text\"", "toon", true, "just text\n", ""},
	{"\"just text\"", "toon", false, "just text\n", ""},
	{"\"just text\"", "jsonl", true, "\"just text\"\n", ""},
	{"\"just text\"", "jsonl", false, "\"just text\"\n", ""},
	{"{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{}, {\"i\":1}]}", "yaml", true, "a:\n  b:\n    c:\n      - d: 1\n      - d: 2\n        e:\n          f: 3\ng:\n  - []\nh:\n  - {}\n  - i: 1\n", ""},
	{"{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{}, {\"i\":1}]}", "yaml", false, "{a: {b: {c: [{d: 1}, {d: 2, e: {f: 3}}]}}, g: [[]], h: [{}, {i: 1}]}\n", ""},
	{"{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{}, {\"i\":1}]}", "toml", true, "g = [[]]\n\n[[a.b.c]]\nd = 1\n\n[[a.b.c]]\nd = 2\n\n[a.b.c.e]\nf = 3\n\n[[h]]\n\n[[h]]\ni = 1\n", ""},
	{"{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{}, {\"i\":1}]}", "toml", false, "a = {b = {c = [{d = 1}, {d = 2, e = {f = 3}}]}}\ng = [[]]\nh = [{}, {i = 1}]\n", ""},
	{"{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{}, {\"i\":1}]}", "toon", true, "a:\n  b:\n    c[2]:\n      - d: 1\n      - d: 2\n        e:\n          f: 3\ng[1]:\n  - [0]:\nh[2]:\n  -\n  - i: 1\n", ""},
	{"{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{}, {\"i\":1}]}", "toon", false, "a:\n  b:\n    c[2]:\n      - d: 1\n      - d: 2\n        e:\n          f: 3\ng[1]:\n  - [0]:\nh[2]:\n  -\n  - i: 1\n", ""},
	{"{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{}, {\"i\":1}]}", "jsonl", true, "{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{},{\"i\":1}]}\n", ""},
	{"{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{}, {\"i\":1}]}", "jsonl", false, "{\"a\":{\"b\":{\"c\":[{\"d\":1},{\"d\":2,\"e\":{\"f\":3}}]}},\"g\":[[]],\"h\":[{},{\"i\":1}]}\n", ""},
	{"7", "yaml", true, "7\n", ""},
	{"7", "yaml", false, "7\n", ""},
	{"7", "toml", true, "", "line 1, column 1: TOML needs an object at the top, but this document is a number"},
	{"7", "toml", false, "", "line 1, column 1: TOML needs an object at the top, but this document is a number"},
	{"7", "toon", true, "7\n", ""},
	{"7", "toon", false, "7\n", ""},
	{"7", "jsonl", true, "7\n", ""},
	{"7", "jsonl", false, "7\n", ""},
	{"[]", "yaml", true, "[]\n", ""},
	{"[]", "yaml", false, "[]\n", ""},
	{"[]", "toml", true, "", "line 1, column 1: TOML needs an object at the top, but this document is an array"},
	{"[]", "toml", false, "", "line 1, column 1: TOML needs an object at the top, but this document is an array"},
	{"[]", "toon", true, "[0]:\n", ""},
	{"[]", "toon", false, "[0]:\n", ""},
	{"[]", "jsonl", true, "", ""},
	{"[]", "jsonl", false, "", ""},
	{"{}", "yaml", true, "{}\n", ""},
	{"{}", "yaml", false, "{}\n", ""},
	{"{}", "toml", true, "", ""},
	{"{}", "toml", false, "", ""},
	{"{}", "toon", true, "", ""},
	{"{}", "toon", false, "", ""},
	{"{}", "jsonl", true, "{}\n", ""},
	{"{}", "jsonl", false, "{}\n", ""},
}

func TestWritings(t *testing.T) {
	for _, w := range writings {
		res, err := Convert(w.in, FormatJSON, w.to, Options{Pretty: w.pretty})
		switch {
		case w.err != "" && (err == nil || err.Error() != w.err):
			t.Errorf("%s pretty=%v %q: error %v, want %q", w.to, w.pretty, w.in, err, w.err)
		case w.err == "" && err != nil:
			t.Errorf("%s pretty=%v %q: %v", w.to, w.pretty, w.in, err)
		case res.Output != w.want:
			t.Errorf("%s pretty=%v %q:\n got %q\nwant %q", w.to, w.pretty, w.in, res.Output, w.want)
		}
	}
}

func TestWritingJSONIndents(t *testing.T) {
	res, err := Convert(`{"a":[1,{"b":null}],"c":{}}`, FormatJSON, FormatJSON, Options{Pretty: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"a\": [\n    1,\n    {\n      \"b\": null\n    }\n  ],\n  \"c\": {}\n}\n"; res.Output != want {
		t.Errorf("got %q, want %q", res.Output, want)
	}
	res, _ = Convert("[1,\n 2]", FormatAuto, FormatJSONC, Options{})
	if res.Output != "[1,2]\n" || res.From != FormatJSON {
		t.Errorf("got %q from %s", res.Output, res.From)
	}
	res, _ = Convert(`{"a": 1}`+"\n"+`{"a": 2}`, FormatJSONL, FormatJSON, Options{Pretty: true})
	if res.Output != "[\n  {\n    \"a\": 1\n  },\n  {\n    \"a\": 2\n  }\n]\n" {
		t.Errorf("got %q", res.Output)
	}
}

func TestDetect(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`{"a": 1}`, FormatJSON},
		{`[1, 2]`, FormatJSON},
		{`"text"`, FormatJSON},
		{`42`, FormatJSON},
		{"{\"a\": 1,}", FormatJSONC},
		{"// c\n{\"a\": 1}", FormatJSONC},
		{"{\"a\": 1}\n{\"a\": 2}\n", FormatJSONL},
		{"[1]\n[2]\n", FormatJSONL},
		{"a = 1\nb = 2\n", FormatTOML},
		{"[package]\nname = \"x\"\n", FormatTOML},
		{"a: 1\nb: [1, 2]\n", FormatYAML},
		{"- a\n- b\n", FormatYAML},
		{"[a, b]", FormatYAML},
		{"hello", FormatYAML},
		{"items[2]{id,name}:\n  1,A\n  2,B\n", FormatTOON},
		{"tags[2]: a,b\nname: x\n", FormatTOON},
		{"[3]: 1,2,3", FormatTOON},
		{"a: 1\n  b: 2", FormatYAML},
		{"{\"a\": 1 \"b\": 2}", FormatJSON},
		{"[1, 2", FormatJSON},
		{"{\"a\":1}\n{\"a\": }", FormatJSONL},
		{"x = \n", FormatTOML},
		{"a = 1\n[b", FormatTOML},
	} {
		if got := Detect(c.in); got != c.want {
			t.Errorf("Detect(%q) = %s, want %s", c.in, got, c.want)
		}
	}
	for _, p := range Presets() {
		if got := Detect(p.Text); got != p.Format {
			t.Errorf("the preset %s is detected as %s, not %s", p.ID, got, p.Format)
		}
	}
}

func TestPresetsConvertToEveryFormat(t *testing.T) {
	for _, p := range Presets() {
		for _, f := range Formats() {
			res, err := Convert(p.Text, FormatAuto, f.ID, Options{Pretty: true})
			if err != nil {
				if f.ID == FormatTOML && strings.Contains(err.Error(), "null") || f.ID == FormatTOML && strings.Contains(err.Error(), "needs an object") {
					continue
				}
				t.Errorf("%s to %s: %v", p.ID, f.ID, err)
				continue
			}
			if res.From != p.Format || res.Output == "" {
				t.Errorf("%s to %s: read as %s, wrote %q", p.ID, f.ID, res.From, res.Output)
			}
			// What was written reads back as the same document.
			before, _ := Parse(p.Text, p.Format)
			after, err := Parse(res.Output, f.ID)
			if f.ID == FormatJSONL && before.Kind != jsontree.Array {
				before = jsontree.NewArray(before)
			}
			if err != nil {
				t.Errorf("%s to %s does not read back: %v", p.ID, f.ID, err)
			} else if canonical(stripDates(before)) != canonical(stripDates(after)) {
				t.Errorf("%s to %s reads back as another document:\n%s", p.ID, f.ID, res.Output)
			}
		}
		if p.To == "" {
			t.Errorf("the preset %s has no target format", p.ID)
		}
	}
}

// stripDates turns dates into the strings other formats keep them as.
func stripDates(v *jsontree.Value) *jsontree.Value {
	switch v.Kind {
	case jsontree.DateTime:
		return jsontree.NewString(v.Raw)
	case jsontree.Array:
		out := jsontree.NewArray()
		for _, item := range v.Items {
			out.Items = append(out.Items, stripDates(item))
		}
		return out
	case jsontree.Object:
		out := jsontree.NewObject()
		for _, m := range v.Members {
			out.Set(m.Key, stripDates(m.Value))
		}
		return out
	}
	return v
}

func TestInputIsCleanedUp(t *testing.T) {
	for _, c := range []struct{ from, in, want string }{
		{FormatJSON, "\uFEFF{\"a\":1}", `{"a":1}` + "\n"},
		{FormatYAML, "a: 1\r\nb: |\r\n  x\r\n  y\r\n", `{"a":1,"b":"x\ny\n"}` + "\n"},
		{FormatTOML, "a = 1\r\n[t]\r\nb = \"\"\"\r\nx\r\ny\"\"\"\r\n", `{"a":1,"t":{"b":"x\ny"}}` + "\n"},
		{FormatJSONL, "{\"a\":1}\r\n{\"a\":2}\r\n", `[{"a":1},{"a":2}]` + "\n"},
		{FormatYAML, "a: 1\rb: 2\r", `{"a":1,"b":2}` + "\n"},
	} {
		res, err := Convert(c.in, c.from, FormatJSON, Options{})
		if err != nil || res.Output != c.want {
			t.Errorf("%s %q: got %q, %v; want %q", c.from, c.in, res.Output, err, c.want)
		}
	}
	for _, in := range []string{"", "   ", "\n\n", "\t \n", "\uFEFF"} {
		for _, from := range []string{FormatAuto, FormatJSON, FormatYAML, FormatTOML, FormatTOON, FormatJSONL} {
			_, err := Convert(in, from, FormatJSON, Options{})
			if err == nil || err.Error() != "Nothing to convert: the input is empty" {
				t.Errorf("%s %q: %v", from, in, err)
			}
		}
	}
	if _, err := Convert("a: \xff", FormatYAML, FormatJSON, Options{}); err == nil || err.Error() != "The input is not valid Unicode text" {
		t.Errorf("invalid text: %v", err)
	}
	if _, err := Convert("{}", "ini", FormatJSON, Options{}); err == nil {
		t.Error("an unknown format is accepted")
	}
	if _, err := Convert("{}", FormatJSON, "ini", Options{}); err == nil {
		t.Error("an unknown target format is accepted")
	}
}

func TestErrorPlacesCountCharacters(t *testing.T) {
	for _, c := range []struct{ from, in, want string }{
		{FormatYAML, "é: 1\nü: [1, 2\n", "line 3, column 1: Unexpected end of input, expected \",\" or \"]\""},
		{FormatYAML, "日本: x y: z", "line 1, column 8: Mapping values are not allowed here: put a key on its own line or quote the text"},
		{FormatYAML, "a: \"😀\" @", "line 1, column 8: Unexpected \"@\" after the end of the value"},
		{FormatTOML, "\"ключ\" = 1\n\"другой\" = !", "line 2, column 12: Invalid value \"!\""},
		{FormatTOON, "ключ: 1\n  x", "line 2, column 3: Unexpected indentation"},
		{FormatJSON, "{\"é\": \"😀\", x}", "line 1, column 12: Unexpected \"x\", expected a string key (keys must be in double quotes)"},
	} {
		_, err := Convert(c.in, c.from, FormatJSON, Options{})
		if err == nil || err.Error() != c.want {
			t.Errorf("%s %q: got %v, want %q", c.from, c.in, err, c.want)
		}
	}
}

func TestIncompatibleRootsSayWhere(t *testing.T) {
	for _, c := range []struct{ from, in, want string }{
		{FormatJSON, "[1, 2]", "line 1, column 1: TOML needs an object at the top, but this document is an array"},
		{FormatJSON, "\n\n  \"text\"", "line 3, column 3: TOML needs an object at the top, but this document is a string"},
		{FormatJSONC, "// note\n/* more */ 5", "line 2, column 12: TOML needs an object at the top, but this document is a number"},
		{FormatYAML, "# c\n---\n- a\n- b", "line 3, column 1: TOML needs an object at the top, but this document is an array"},
		{FormatJSONL, "{\"a\":1}\n{\"a\":2}", "line 1, column 1: TOML needs an object at the top, but this document is an array"},
		{FormatJSON, "{\"a\": [1, null]}", "line 1, column 1: TOML has no null, and \"a[1]\" is null: remove it or give it a value"},
	} {
		_, err := Convert(c.in, c.from, FormatTOML, Options{})
		if err == nil || err.Error() != c.want {
			t.Errorf("%s %q: got %v, want %q", c.from, c.in, err, c.want)
		}
	}
}

func TestDeepDocumentsAreRefused(t *testing.T) {
	deep := MaxDepth + 50
	for _, c := range []struct{ from, in string }{
		{FormatYAML, strings.Repeat("[", deep) + strings.Repeat("]", deep)},
		{FormatYAML, strings.Repeat("- ", deep) + "x"},
		{FormatTOML, "a = " + strings.Repeat("[", deep) + strings.Repeat("]", deep)},
		{FormatTOON, func() string {
			var b strings.Builder
			for i := range deep {
				b.WriteString(strings.Repeat("  ", i) + "a:\n")
			}
			return b.String()
		}()},
		{FormatJSON, strings.Repeat("[", deep) + strings.Repeat("]", deep)},
	} {
		if _, err := Convert(c.in, c.from, FormatJSON, Options{}); err == nil {
			t.Errorf("%s: a document nested %d deep is read", c.from, deep)
		}
	}
	okay := strings.Repeat("[", 500) + strings.Repeat("]", 500)
	if _, err := Convert(okay, FormatYAML, FormatYAML, Options{Pretty: true}); err != nil {
		t.Errorf("a document nested 500 deep: %v", err)
	}
}

// Whatever is thrown at the readers, they answer with a result or an error
// that says where, and never stop.
func TestDamagedDocumentsNeverCrash(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	var seeds []string
	for _, f := range []string{FormatYAML, FormatTOML, FormatTOON, FormatJSONC, FormatJSONL} {
		for range 150 {
			tree := randomTree(r, treeOptions{dates: f == FormatTOML, control: true, maxDepth: 3}, 0)
			if f == FormatTOML && tree.Kind != jsontree.Object {
				continue
			}
			text, err := Write(tree, f, r.Intn(2) == 0)
			if err == nil {
				seeds = append(seeds, text)
			}
		}
	}
	alphabet := []string{" ", "\n", "\t", ":", ",", "-", "\"", "'", "[", "]", "{", "}", "#", "|", ">", "=", ".", "&", "*", "!", "\\", "é", "😀", "0", "1", "e", "-", "2024-01-01"}
	for _, seed := range seeds {
		for range 12 {
			text := seed
			for range r.Intn(3) + 1 {
				at := 0
				if text != "" {
					at = r.Intn(len(text) + 1)
				}
				for at < len(text) && at > 0 && text[at]&0xc0 == 0x80 {
					at--
				}
				switch r.Intn(3) {
				case 0:
					text = text[:at] + alphabet[r.Intn(len(alphabet))] + text[at:]
				case 1:
					end := min(at+r.Intn(4), len(text))
					for end < len(text) && text[end]&0xc0 == 0x80 {
						end++
					}
					text = text[:at] + text[end:]
				default:
					text = text[:at]
				}
			}
			for _, from := range []string{FormatAuto, FormatYAML, FormatTOML, FormatTOON, FormatJSONC, FormatJSONL} {
				for _, to := range []string{FormatJSON, FormatYAML, FormatTOML, FormatTOON} {
					_, err := Convert(text, from, to, Options{Pretty: true})
					if err != nil {
						var e *Error
						if !asError(err, &e) {
							t.Fatalf("%s %q: %v is not an Error", from, text, err)
						}
						if e.Line != 0 && (e.Line < 1 || e.Column < 1) {
							t.Fatalf("%s %q: the place of %v is not valid", from, text, err)
						}
						if e.Line == 0 && e.Message != "Nothing to convert: the input is empty" {
							t.Fatalf("%s %q: %v has no place", from, text, err)
						}
					}
				}
			}
		}
	}
}
