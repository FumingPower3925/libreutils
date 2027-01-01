package caseconv

import (
	"slices"
	"strings"
	"testing"
)

func TestSplitWords(t *testing.T) {
	for text, want := range map[string][]string{
		"parseHTMLString":      {"parse", "HTML", "String"},
		"userID":               {"user", "ID"},
		"XMLHttpRequest":       {"XML", "Http", "Request"},
		"user_profile-page.v2": {"user", "profile", "page", "v2"},
		"Hello, World!":        {"Hello", "World"},
		"html5Parser":          {"html5", "Parser"},
		"HTML5Parser":          {"HTML5", "Parser"},
		"getHTTPResponseCode":  {"get", "HTTP", "Response", "Code"},
		"3D models 2.0":        {"3D", "models", "2", "0"},
		"v2API":                {"v2API"},
		"don't stop":           {"dont", "stop"},
		"SCREAMING_SNAKE":      {"SCREAMING", "SNAKE"},
		"  spaced   out  ":     {"spaced", "out"},
		"Café naïve":           {"Café", "naïve"},
		"e\u0301cole":          {"e\u0301cole"},
		"A":                    {"A"},
		"ABC":                  {"ABC"},
		"???":                  nil,
		"":                     nil,
		"日本語 テキスト":             {"日本語", "テキスト"},
	} {
		if got := splitWords(text); !slices.Equal(got, want) {
			t.Errorf("splitWords(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestEveryCase(t *testing.T) {
	want := map[string]map[string]string{
		"parseHTMLString": {
			"slug": "parsehtmlstring", "camel": "parseHtmlString", "pascal": "ParseHtmlString", "snake": "parse_html_string", "screaming": "PARSE_HTML_STRING",
			"kebab": "parse-html-string", "cobol": "PARSE-HTML-STRING", "dot": "parse.html.string", "path": "parse/html/string", "title": "Parse Html String",
			"sentence": "Parse html string", "lower": "parsehtmlstring", "upper": "PARSEHTMLSTRING",
		},
		"userID":         {"snake": "user_id", "camel": "userId", "pascal": "UserId", "kebab": "user-id", "slug": "userid"},
		"XMLHttpRequest": {"snake": "xml_http_request", "camel": "xmlHttpRequest", "pascal": "XmlHttpRequest", "cobol": "XML-HTTP-REQUEST"},
		"Café naïve": {
			"slug": "cafe-naive", "camel": "caféNaïve", "pascal": "CaféNaïve", "snake": "café_naïve", "title": "Café Naïve", "sentence": "Café naïve", "lower": "café naïve", "upper": "CAFÉ NAÏVE",
		},
		"the quick BROWN fox. it's OVER! really?": {
			"title": "The Quick Brown Fox. It's Over! Really?", "sentence": "The quick brown fox. It's over! Really?", "lower": "the quick brown fox. it's over! really?",
			"upper": "THE QUICK BROWN FOX. IT'S OVER! REALLY?", "snake": "the_quick_brown_fox_its_over_really", "slug": "the-quick-brown-fox-its-over-really",
		},
		"user_profile":  {"title": "User Profile", "sentence": "User profile", "camel": "userProfile"},
		"3D models 2.0": {"sentence": "3d models 2.0", "title": "3d Models 2.0", "camel": "3dModels20", "snake": "3d_models_2_0"},
	}
	for text, cases := range want {
		res, err := Convert(text, DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Outputs) != len(Cases) {
			t.Fatalf("%d outputs", len(res.Outputs))
		}
		got := map[string]string{}
		for i, o := range res.Outputs {
			if o.Key != Cases[i].Key || o.Label != Cases[i].Label {
				t.Errorf("output %d is %s, want %s", i, o.Key, Cases[i].Key)
			}
			got[o.Key] = o.Value
		}
		for key, value := range cases {
			if got[key] != value {
				t.Errorf("%q as %s: got %q, want %q", text, key, got[key], value)
			}
		}
		if len(res.Warnings) != 0 {
			t.Errorf("%q: warnings %v", text, res.Warnings)
		}
	}
}

func TestSlug(t *testing.T) {
	for _, tc := range []struct {
		text, sep string
		max       int
		want      string
	}{
		{"Café naïve", "-", 0, "cafe-naive"},
		{"Café naïve", "_", 0, "cafe_naive"},
		{"  Hello,   World!  ", "-", 0, "hello-world"},
		{"Crème brûlée à l'orange", "-", 0, "creme-brulee-a-lorange"},
		{"Straße Größe Ærø Œuvre Łódź", "-", 0, "strasse-grosse-aero-oeuvre-lodz"},
		{"e\u0301cole cafe\u0301", "-", 0, "ecole-cafe"},
		{"The quick brown fox jumps", "-", 10, "the-quick"},
		{"The quick brown fox jumps", "-", 9, "the-quick"},
		{"The quick brown fox jumps", "-", 8, "the"},
		{"The quick brown fox jumps", "-", 3, "the"},
		{"The quick brown fox jumps", "-", 2, "th"},
		{"Supercalifragilistic", "-", 5, "super"},
		{"abc def", "_", 3, "abc"},
		{"a--b__c", "-", 0, "a-b-c"},
		{"你好 世界", "-", 0, ""},
		{"!!! ???", "-", 0, ""},
		{"Tom & Jerry 2", "-", 0, "tom-jerry-2"},
	} {
		if got := Slug(tc.text, tc.sep, tc.max); got != tc.want {
			t.Errorf("Slug(%q, %q, %d) = %q, want %q", tc.text, tc.sep, tc.max, got, tc.want)
		}
	}
}

func TestBatch(t *testing.T) {
	res, err := Convert("  First Line \r\nsecond_line\n\nthirdLine\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if res.Lines != 4 {
		t.Errorf("%d lines", res.Lines)
	}
	values := map[string]string{}
	for _, o := range res.Outputs {
		values[o.Key] = o.Value
	}
	if values["snake"] != "first_line\nsecond_line\n\nthird_line" || values["slug"] != "first-line\nsecond-line\n\nthirdline" || values["title"] != "First Line\nSecond Line\n\nThird Line" {
		t.Errorf("%+v", values)
	}
}

func TestEmptyAndPunctuation(t *testing.T) {
	for _, text := range []string{"", "  ", "\n\n", " \t\r\n"} {
		res, err := Convert(text, DefaultOptions())
		if err != nil || res.Lines != 0 || len(res.Warnings) != 0 || len(res.Outputs) != len(Cases) {
			t.Errorf("%q: %+v, %v", text, res, err)
		}
		for _, o := range res.Outputs {
			if o.Value != "" {
				t.Errorf("%q as %s is %q", text, o.Key, o.Value)
			}
		}
	}
	res, _ := Convert("?!...", DefaultOptions())
	if len(res.Warnings) != 1 || !strings.HasPrefix(res.Warnings[0], "The slug is empty") || res.Outputs[0].Value != "" || res.Outputs[3].Value != "" {
		t.Errorf("punctuation only: %+v", res)
	}
	res, _ = Convert("ok\n你好\n***\nfine", DefaultOptions())
	if !slices.Equal(res.Warnings, []string{
		"Line 2: the slug is empty, because the line has no letters or digits that can be written in ASCII.",
		"Line 3: the slug is empty, because the line has no letters or digits that can be written in ASCII.",
	}) {
		t.Errorf("batch warnings: %v", res.Warnings)
	}
	if res.Outputs[0].Value != "ok\n\n\nfine" || res.Outputs[1].Value != "ok\n你好\n\nfine" {
		t.Errorf("batch: %+v", res.Outputs[:2])
	}
}

func TestOptions(t *testing.T) {
	for _, o := range []Options{{"", 0}, {".", 0}, {"-", -1}, {"-", 1001}} {
		if _, err := Convert("x", o); err == nil {
			t.Errorf("Convert accepted %+v", o)
		}
	}
	for text, want := range map[string]int{"": 0, " 0 ": 0, "60": 60, "1000": 1000, "007": 7} {
		if got, err := ParseMaxLength(text); err != nil || got != want {
			t.Errorf("ParseMaxLength(%q) = %d, %v", text, got, err)
		}
	}
	for _, text := range []string{"-1", "1.5", "abc", "1001", "99999", "1e3", "+5"} {
		if _, err := ParseMaxLength(text); err == nil {
			t.Errorf("ParseMaxLength(%q) succeeded", text)
		}
	}
}

func TestSampleText(t *testing.T) {
	res, err := Convert(SampleText, DefaultOptions())
	if err != nil || res.Lines != 5 || len(res.Warnings) != 0 {
		t.Fatalf("%+v, %v", res, err)
	}
	if got, want := res.Outputs[3].Value, "café_naïve_the_quick_brown_fox\nparse_html_string\nuser_id\nget_http_response_code\nuser_profile_page_v2"; got != want {
		t.Errorf("snake:\n%s\nwant\n%s", got, want)
	}
}

func TestTransliteration(t *testing.T) {
	for r, want := range map[rune]string{'é': "e", 'ß': "ss", 'Æ': "AE", 'ł': "l", 'ő': "o", 'Ș': "S"} {
		if got, ok := Transliterate(r); !ok || got != want {
			t.Errorf("Transliterate(%q) = %q, %v", r, got, ok)
		}
	}
	if _, ok := Transliterate('a'); ok {
		t.Error("plain ASCII is in the table")
	}
}
