package envelope

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestParseLegacyPayload(t *testing.T) {
	type fields struct {
		version, iter                       int
		hasVersion, hasIter                 bool
		alg, salt, iv, data, name, mimeType string
	}
	tests := []struct {
		name string
		doc  string
		want fields
	}{
		{
			name: "as the first release wrote it",
			doc:  `{"v":1,"alg":"AES-256-GCM","salt":"c2FsdA==","iv":"aXY=","data":"ZGF0YQ==","iter":100000}`,
			want: fields{version: 1, hasVersion: true, iter: 100000, hasIter: true, alg: "AES-256-GCM", salt: "c2FsdA==", iv: "aXY=", data: "ZGF0YQ=="},
		},
		{
			name: "with the hints of an encrypted file",
			doc:  `{"v":1,"alg":"AES-128-GCM","salt":"cw==","iv":"aQ==","data":"ZA==","iter":1,"filename":"holiday photo.jpg","mimeType":"image/jpeg"}`,
			want: fields{version: 1, hasVersion: true, iter: 1, hasIter: true, alg: "AES-128-GCM", salt: "cw==", iv: "aQ==", data: "ZA==", name: "holiday photo.jpg", mimeType: "image/jpeg"},
		},
		{
			name: "in another order, with white space",
			doc:  " {\r\n\t\"iter\" : 7 ,\n \"data\" : \"ZA==\" , \"v\" : 1 }\n ",
			want: fields{version: 1, hasVersion: true, iter: 7, hasIter: true, data: "ZA=="},
		},
		{name: "an empty object", doc: `{}`},
		{name: "an empty object with white space", doc: " { } "},
		{
			name: "fields it does not know",
			doc: `{"comment":"hello","n":-12.5e+3,"ok":true,"no":false,"nothing":null,"list":[1,[2,{"a":[]}],"x"],` +
				`"object":{"v":2,"iter":"text","deep":{"data":[null]}},"v":1,"empty":[],"none":{}}`,
			want: fields{version: 1, hasVersion: true},
		},
		{
			name: "a known field that is null counts as absent",
			doc:  `{"v":null,"alg":null,"salt":null,"iv":null,"data":null,"iter":null,"filename":null,"mimeType":null}`,
		},
		{
			name: "escapes",
			doc:  `{"filename":"a\"b\\c\/d\be\ff\ng\rh\ti\u00e9\u00E9\u0000","alg":"\u0041ES"}`,
			want: fields{name: "a\"b\\c/d\be\ff\ng\rh\ti\u00e9\u00e9\x00", alg: "AES"},
		},
		{
			name: "an escaped key",
			doc:  `{"\u0076":1,"it\u0065r":2}`,
			want: fields{version: 1, hasVersion: true, iter: 2, hasIter: true},
		},
		{
			name: "characters outside the basic plane, written both ways",
			doc:  `{"filename":"🌍 \ud83c\udf0d \uD83C\uDF0D"}`,
			want: fields{name: "🌍 🌍 🌍"},
		},
		{
			name: "half a surrogate pair is no character",
			doc:  `{"filename":"a\ud83cb\udf0dc\ud83c\u0041d\ud83c\ud83c\udf0d\ud83c"}`,
			want: fields{name: "a\ufffdb\ufffdc\ufffdAd\ufffd🌍\ufffd"},
		},
		{
			name: "numbers",
			doc:  `{"v":-0,"iter":999999999}`,
			want: fields{hasVersion: true, iter: 999999999, hasIter: true},
		},
		{
			name: "a number too large to matter",
			doc:  `{"v":18446744073709551617,"iter":-1000000000}`,
			want: fields{version: 1_000_000_000, hasVersion: true, iter: -1_000_000_000, hasIter: true},
		},
		{
			name: "keys are matched exactly",
			doc:  `{"V":1,"ITER":2,"Alg":"x","mimetype":"text/plain","fileName":"n"," v":3,"v ":4}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p, ok := parseLegacyPayload([]byte(test.doc))
			if !ok {
				t.Fatalf("parseLegacyPayload(%s) failed", test.doc)
			}
			got := fields{
				version: p.version, hasVersion: p.hasVersion, iter: p.iter, hasIter: p.hasIter,
				alg: p.alg, salt: string(p.salt), iv: string(p.iv), data: string(p.data),
				name: p.filename, mimeType: p.mimeType,
			}
			if got != test.want {
				t.Errorf("parseLegacyPayload(%s)\n got %+v\nwant %+v", test.doc, got, test.want)
			}
			if !json.Valid([]byte(test.doc)) {
				t.Errorf("the test document is not JSON: %s", test.doc)
			}
		})
	}
}

func TestParseLegacyPayloadRejects(t *testing.T) {
	nested := func(depth int) string {
		return `{"x":` + strings.Repeat("[", depth) + strings.Repeat("]", depth) + `}`
	}
	if _, ok := parseLegacyPayload([]byte(nested(legacyMaxDepth))); !ok {
		t.Errorf("a value nested %d deep was rejected", legacyMaxDepth)
	}

	docs := map[string]string{
		"nothing":                         ``,
		"white space":                     ` `,
		"an array":                        `[{"v":1}]`,
		"a string":                        `"v"`,
		"a number":                        `1`,
		"null":                            `null`,
		"an object that does not end":     `{"v":1`,
		"an object that ends twice":       `{"v":1}}`,
		"two objects":                     `{"v":1}{"v":1}`,
		"text after the object":           `{"v":1} x`,
		"a byte order mark":               "\ufeff{}",
		"a comma too many":                `{"v":1,}`,
		"a comma too early":               `{,"v":1}`,
		"only a comma":                    `{,}`,
		"no comma":                        `{"v":1 "iter":2}`,
		"no colon":                        `{"v" 1}`,
		"no value":                        `{"v":}`,
		"no key":                          `{:1}`,
		"a key that is not a string":      `{v:1}`,
		"a key in single quotes":          `{'v':1}`,
		"a number as key":                 `{1:1}`,
		"a string that does not end":      `{"v`,
		"a value that does not end":       `{"alg":"AES`,
		"a line break in a string":        "{\"alg\":\"AES\n\"}",
		"a tab in a string":               "{\"alg\":\"AES\t\"}",
		"an unknown escape":               `{"alg":"\x41"}`,
		"an escape at the end":            `{"alg":"\`,
		"a short unicode escape":          `{"alg":"\u00e"}`,
		"a unicode escape that is no hex": `{"alg":"\u00zz"}`,
		"a broken second escape":          `{"alg":"\ud83c\uzzzz"}`,
		"the version as a string":         `{"v":"1"}`,
		"the version as a fraction":       `{"v":1.0}`,
		"the version with an exponent":    `{"v":1e0}`,
		"the version as true":             `{"v":true}`,
		"the version as a list":           `{"v":[1]}`,
		"the count as a string":           `{"iter":"100000"}`,
		"the count as a fraction":         `{"iter":100000.5}`,
		"a number with a leading zero":    `{"v":01}`,
		"a number with a plus sign":       `{"v":+1}`,
		"a lone minus sign":               `{"v":-}`,
		"a number that ends in a point":   `{"v":1.}`,
		"a number that starts at a point": `{"x":.5}`,
		"an exponent without digits":      `{"x":1e}`,
		"a hexadecimal number":            `{"x":0x10}`,
		"not a number":                    `{"x":NaN}`,
		"the cipher as a number":          `{"alg":256}`,
		"the salt as a list":              `{"salt":["cw=="]}`,
		"the data as an object":           `{"data":{}}`,
		"the name as a number":            `{"filename":1}`,
		"the version twice":               `{"v":1,"v":1}`,
		"the data twice":                  `{"data":"ZA==","data":"ZA=="}`,
		"null, then a value":              `{"iter":null,"iter":1}`,
		"the same key, escaped":           `{"v":1,"\u0076":1}`,
		"a misspelled word":               `{"x":nul}`,
		"a word in capitals":              `{"x":TRUE}`,
		"a word that runs on":             `{"x":truefalse}`,
		"a list that does not end":        `{"x":[1,2}`,
		"a list with a comma too many":    `{"x":[1,]}`,
		"an inner object without a value": `{"x":{"a"}}`,
		"an inner key that is no string":  `{"x":{1:2}}`,
		"a comment":                       `{"v":1/*one*/}`,
		"nested too deep":                 nested(legacyMaxDepth + 1),
		"nested far too deep":             nested(100_000),
	}
	for name, doc := range docs {
		if p, ok := parseLegacyPayload([]byte(doc)); ok {
			shown := doc
			if len(shown) > 80 {
				shown = shown[:80] + "..."
			}
			t.Errorf("%s: parseLegacyPayload(%s) = %+v, want it rejected", name, shown, p)
		}
	}
}

// The ciphertext of a large file is one long string. Reading it must not
// copy it.
func TestParseLegacyPayloadDoesNotCopyTheData(t *testing.T) {
	doc := []byte(`{"v":1,"data":"` + strings.Repeat("QUJD", 1000) + `","iter":1}`)
	p, ok := parseLegacyPayload(doc)
	if !ok || len(p.data) != 4000 {
		t.Fatalf("parseLegacyPayload = %d bytes of data, %v", len(p.data), ok)
	}
	start := bytes.Index(doc, []byte("QUJD"))
	if &p.data[0] != &doc[start] {
		t.Error("the data was copied out of the document")
	}
	allocs := testing.AllocsPerRun(20, func() { parseLegacyPayload(doc) })
	if allocs != 0 {
		t.Errorf("reading a payload without escapes allocates %v times, want none", allocs)
	}
}

var plainWholeNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

// referenceLegacyPayload reads a payload with the JSON package of the
// standard library, by the rules parseLegacyPayload documents. It is what
// the hand-written reader is checked against.
func referenceLegacyPayload(raw []byte) (legacyPayload, bool) {
	var p legacyPayload
	if !json.Valid(raw) {
		return p, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return p, false
	}
	seen := map[string]bool{}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return p, false
		}
		key := token.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return p, false
		}
		known := map[string]bool{"v": true, "alg": true, "salt": true, "iv": true, "data": true, "iter": true, "filename": true, "mimeType": true}
		if !known[key] {
			if nesting(value) > legacyMaxDepth {
				return p, false
			}
			continue
		}
		if seen[key] {
			return p, false
		}
		seen[key] = true
		if string(value) == "null" {
			continue
		}
		if key == "v" || key == "iter" {
			if !plainWholeNumber.Match(value) {
				return p, false
			}
			digits := strings.TrimPrefix(string(value), "-")
			n := 1_000_000_000
			if len(digits) <= 9 {
				if err := json.Unmarshal([]byte(digits), &n); err != nil {
					return p, false
				}
			}
			if value[0] == '-' {
				n = -n
			}
			if key == "v" {
				p.version, p.hasVersion = n, true
			} else {
				p.iter, p.hasIter = n, true
			}
			continue
		}
		var text string
		if value[0] != '"' || json.Unmarshal(value, &text) != nil {
			return p, false
		}
		switch key {
		case "alg":
			p.alg = text
		case "salt":
			p.salt = []byte(text)
		case "iv":
			p.iv = []byte(text)
		case "data":
			p.data = []byte(text)
		case "filename":
			p.filename = text
		case "mimeType":
			p.mimeType = text
		}
	}
	return p, true
}

// nesting returns how deeply the lists and objects of a JSON value nest.
func nesting(value []byte) int {
	depth, deepest, inString := 0, 0, false
	for i := 0; i < len(value); i++ {
		switch c := value[i]; {
		case inString && c == '\\':
			i++
		case c == '"':
			inString = !inString
		case inString:
		case c == '[' || c == '{':
			depth++
			deepest = max(deepest, depth)
		case c == ']' || c == '}':
			depth--
		}
	}
	return deepest
}

// comparableText reduces text to what both readers must agree on. Bytes that are
// not UTF-8 are replaced by the standard library and kept by the hand-written
// reader, so they are left out, together with the replacement character.
func comparableText(text string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\ufffd", "")
}

func sameLegacyPayload(t *testing.T, raw []byte) {
	t.Helper()
	got, ok := parseLegacyPayload(raw)
	want, wantOK := referenceLegacyPayload(raw)
	if ok != wantOK {
		t.Fatalf("parseLegacyPayload(%q) accepted = %v; the standard library says %v", raw, ok, wantOK)
	}
	if !ok {
		return
	}
	if got.version != want.version || got.hasVersion != want.hasVersion || got.iter != want.iter || got.hasIter != want.hasIter {
		t.Fatalf("parseLegacyPayload(%q): numbers (%d %v, %d %v); the standard library reads (%d %v, %d %v)", raw,
			got.version, got.hasVersion, got.iter, got.hasIter, want.version, want.hasVersion, want.iter, want.hasIter)
	}
	for name, pair := range map[string][2]string{
		"alg": {got.alg, want.alg}, "salt": {string(got.salt), string(want.salt)}, "iv": {string(got.iv), string(want.iv)},
		"data": {string(got.data), string(want.data)}, "filename": {got.filename, want.filename}, "mimeType": {got.mimeType, want.mimeType},
	} {
		if comparableText(pair[0]) != comparableText(pair[1]) {
			t.Fatalf("parseLegacyPayload(%q): %s = %q; the standard library reads %q", raw, name, pair[0], pair[1])
		}
	}
}

// legacyPayloadSeeds are documents of every kind the reader meets.
func legacyPayloadSeeds(t testing.TB) [][]byte {
	seeds := [][]byte{
		[]byte(`{}`),
		[]byte(`{"v":1,"alg":"AES-256-GCM","salt":"c2FsdA==","iv":"aXY=","data":"ZGF0YQ==","iter":100000}`),
		[]byte(`{"v":1,"alg":"AES-128-GCM","salt":"cw==","iv":"aQ==","data":"ZA==","iter":1,"filename":"a\"b\\c\/d\be\ff\ng\rh\ti\u00e9.txt","mimeType":"text/plain"}`),
		[]byte(` { "iter" : 7 , "data" : "ZA==" , "v" : 1 } `),
		[]byte(`{"comment":"x","n":-12.5e+3,"ok":true,"no":false,"nothing":null,"list":[1,[2,{"a":[]}],"x"],"object":{"v":2},"v":1}`),
		[]byte(`{"v":null,"alg":null,"iter":null,"filename":null}`),
		[]byte(`{"filename":"🌍 \ud83c\udf0d a\ud83cb\udf0dc\ud83c\u0041"}`),
		[]byte(`{"v":18446744073709551617,"iter":-1000000000}`),
		[]byte(`{"v":1,"v":1}`),
		[]byte(`{"x":1,"x":2,"v":1.0}`),
		[]byte(`{"v":"1","iter":[1]}`),
		[]byte(`{"\u0076":1,"it\u0065r":2}`),
		[]byte("{\"filename\":\"bad \xff\xfe utf8\",\"alg\":\"\xc3\"}"),
		[]byte(`{"x":[[[[[[[[[[[[[[[[1]]]]]]]]]]]]]]]]}`),
		[]byte(`{"x":[[[[[[[[[[[[[[[[[1]]]]]]]]]]]]]]]]]}`),
		[]byte(`[{"v":1}]`),
		[]byte(`{"v":1,}`),
		[]byte(`{"v":01}`),
	}
	fixtures, err := filepath.Glob("testdata/legacy_v1/*.txt")
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no legacy fixtures: %v", err)
	}
	for _, name := range fixtures {
		encoded, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := decodeLegacyBase64(string(encoded))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		seeds = append(seeds, raw)
	}
	return seeds
}

// Every payload the standard library can write, the reader reads back.
func TestParseLegacyPayloadReadsWhatJSONWrites(t *testing.T) {
	type payload struct {
		V        int    `json:"v"`
		Alg      string `json:"alg"`
		Salt     string `json:"salt"`
		IV       string `json:"iv"`
		Data     string `json:"data"`
		Iter     int    `json:"iter"`
		Filename string `json:"filename,omitempty"`
		MIMEType string `json:"mimeType,omitempty"`
	}
	names := []string{
		"", "report.pdf", "holiday photo.jpg", `quote".txt`, `back\slash.txt`, "tab\there.txt", "line\nbreak.txt",
		"<script>&amp;</script>.html", "naïve café.txt", "日本語のファイル.txt", "emoji 🌍🎉.png", "\u2028\u2029.txt",
		"nul\x00.bin", "del\x7f.bin", "c1\u0085.txt", "../../etc/passwd", strings.Repeat("long", 200),
	}
	for i, name := range names {
		for _, escapeHTML := range []bool{true, false} {
			in := payload{V: 1, Alg: "AES-256-GCM", Salt: "c2FsdA==", IV: "aXY=", Data: "ZGF0YQ==", Iter: 100_000 + i, Filename: name, MIMEType: "text/plain"}
			var doc bytes.Buffer
			enc := json.NewEncoder(&doc)
			enc.SetEscapeHTML(escapeHTML)
			if err := enc.Encode(in); err != nil {
				t.Fatal(err)
			}
			p, ok := parseLegacyPayload(doc.Bytes())
			if !ok {
				t.Fatalf("parseLegacyPayload(%s) failed", doc.Bytes())
			}
			out := payload{V: p.version, Alg: p.alg, Salt: string(p.salt), IV: string(p.iv), Data: string(p.data), Iter: p.iter, Filename: p.filename, MIMEType: p.mimeType}
			if out != in || !p.hasVersion || !p.hasIter {
				t.Errorf("parseLegacyPayload(%s)\n got %+v\nwant %+v", doc.Bytes(), out, in)
			}
			sameLegacyPayload(t, doc.Bytes())
		}
	}
}

func TestParseLegacyPayloadAgreesWithTheStandardLibrary(t *testing.T) {
	for _, seed := range legacyPayloadSeeds(t) {
		sameLegacyPayload(t, seed)
		// Every way of cutting a document short, and every single byte put
		// in or changed, is a document too.
		for cut := range seed {
			sameLegacyPayload(t, seed[:cut])
		}
		if len(seed) > 400 {
			continue
		}
		for i := range seed {
			for _, c := range []byte(`"\{}[]:,0-.eEu x` + "\n\x00\xff") {
				changed := bytes.Clone(seed)
				changed[i] = c
				sameLegacyPayload(t, changed)
				inserted := append(append(bytes.Clone(seed[:i]), c), seed[i:]...)
				sameLegacyPayload(t, inserted)
			}
		}
	}
}

func FuzzLegacyPayload(f *testing.F) {
	for _, seed := range legacyPayloadSeeds(f) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		sameLegacyPayload(t, raw)
	})
}
