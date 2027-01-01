package docconv

import (
	"maps"
	"strings"
)

// The PDF writer uses the standard fonts every reader has: Helvetica and
// Courier, each in four faces. The widths are those of the Adobe font
// metrics, in thousandths of the font size, for the Windows Western
// encoding (code page 1252).

// helvRegular and helvBold are the widths of the codes 32 to 126.
var helvRegular = [95]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
}

var helvBold = [95]int{
	278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611,
	975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556,
	333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611,
	611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584,
}

// winAnsiHigh are the characters of the codes 128 to 159.
var winAnsiHigh = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

// winAnsiRune is the character a Windows Western code stands for.
func winAnsiRune(code int) rune {
	switch {
	case code >= 0x80 && code < 0xA0:
		return winAnsiHigh[code-0x80]
	case code < 0x20:
		return ' '
	}
	return rune(code)
}

// winAnsiCode is the Windows Western code of a character.
func winAnsiCode(r rune) (int, bool) {
	switch {
	case r >= 0x20 && r < 0x7F, r >= 0xA0 && r <= 0xFF:
		return int(r), true
	}
	for i, h := range winAnsiHigh {
		if h == r && r != 0xFFFD {
			return 0x80 + i, true
		}
	}
	return 0, false
}

// latinBase gives the letter an accented character of the codes 192 to 255
// has its width from; a space stands for a character that has its own width.
const latinBase = "AAAAAA CEEEEIIII NOOOOO  UUUUY  aaaaaa ceeeeiiii nooooo  uuuuy y"

// helvWidth is the width of a code in Helvetica, or Helvetica Bold.
func helvWidth(code int, bold bool) int {
	tbl := &helvRegular
	if bold {
		tbl = &helvBold
	}
	switch {
	case code >= 32 && code <= 126:
		return tbl[code-32]
	case code >= 0xC0:
		if b := latinBase[code-0xC0]; b != ' ' {
			return helvWidth(int(b), bold)
		}
		switch code {
		case 0xC6:
			return 1000
		case 0xD0:
			return 722
		case 0xD7, 0xF7:
			return 584
		case 0xD8:
			return 778
		case 0xDE:
			return 667
		case 0xDF:
			return 611
		case 0xE6:
			return 889
		case 0xF0:
			if bold {
				return 611
			}
			return 556
		case 0xF8:
			return 611
		case 0xFE:
			if bold {
				return 611
			}
			return 556
		}
		return 556
	case code >= 0xA0:
		return latinSymbols[code-0xA0]
	case code >= 0x80:
		w := [32]int{
			556, 556, 222, 556, 333, 1000, 556, 556, 333, 1000, 667, 333, 1000, 556, 611, 556,
			556, 222, 222, 333, 333, 350, 556, 1000, 333, 1000, 500, 333, 944, 556, 500, 667,
		}[code-0x80]
		if bold {
			switch code {
			case 0x82, 0x91, 0x92:
				return 278
			case 0x84, 0x93, 0x94:
				return 500
			}
		}
		return w
	}
	return 278
}

// latinSymbols are the widths of the codes 160 to 191.
var latinSymbols = [32]int{
	278, 333, 556, 556, 556, 556, 260, 556, 333, 737, 370, 556, 584, 333, 737, 333,
	400, 584, 333, 333, 333, 556, 537, 278, 333, 333, 365, 556, 834, 834, 834, 611,
}

// glyphNames maps the names of glyphs that a PDF font may assign to codes to
// characters: the ASCII set, the usual punctuation and the Latin-1 letters.
var glyphNames = func() map[string]rune {
	m := map[string]rune{}
	ascii := "space exclam quotedbl numbersign dollar percent ampersand quotesingle parenleft parenright asterisk plus comma hyphen period slash zero one two three four five six seven eight nine colon semicolon less equal greater question at"
	for i, n := range strings.Fields(ascii) {
		m[n] = rune(32 + i)
	}
	for c := 'A'; c <= 'Z'; c++ {
		m[string(c)] = c
	}
	for c := 'a'; c <= 'z'; c++ {
		m[string(c)] = c
	}
	for i, n := range strings.Fields("bracketleft backslash bracketright asciicircum underscore grave") {
		m[n] = rune(91 + i)
	}
	for i, n := range strings.Fields("braceleft bar braceright asciitilde") {
		m[n] = rune(123 + i)
	}
	latin := "nbspace exclamdown cent sterling currency yen brokenbar section dieresis copyright ordfeminine guillemotleft logicalnot sfthyphen registered macron degree plusminus twosuperior threesuperior acute mu paragraph periodcentered cedilla onesuperior ordmasculine guillemotright onequarter onehalf threequarters questiondown " +
		"Agrave Aacute Acircumflex Atilde Adieresis Aring AE Ccedilla Egrave Eacute Ecircumflex Edieresis Igrave Iacute Icircumflex Idieresis Eth Ntilde Ograve Oacute Ocircumflex Otilde Odieresis multiply Oslash Ugrave Uacute Ucircumflex Udieresis Yacute Thorn germandbls " +
		"agrave aacute acircumflex atilde adieresis aring ae ccedilla egrave eacute ecircumflex edieresis igrave iacute icircumflex idieresis eth ntilde ograve oacute ocircumflex otilde odieresis divide oslash ugrave uacute ucircumflex udieresis yacute thorn ydieresis"
	for i, n := range strings.Fields(latin) {
		m[n] = rune(0xA0 + i)
	}
	maps.Copy(m, map[string]rune{
		"bullet": 0x2022, "endash": 0x2013, "emdash": 0x2014, "quoteleft": 0x2018, "quoteright": 0x2019, "quotedblleft": 0x201C,
		"quotedblright": 0x201D, "quotesinglbase": 0x201A, "quotedblbase": 0x201E, "ellipsis": 0x2026, "dagger": 0x2020,
		"daggerdbl": 0x2021, "perthousand": 0x2030, "guilsinglleft": 0x2039, "guilsinglright": 0x203A, "Euro": 0x20AC,
		"trademark": 0x2122, "fi": 0xFB01, "fl": 0xFB02, "florin": 0x0192, "OE": 0x0152, "oe": 0x0153, "Scaron": 0x0160,
		"scaron": 0x0161, "Zcaron": 0x017D, "zcaron": 0x017E, "Ydieresis": 0x0178, "circumflex": 0x02C6, "tilde": 0x02DC,
		"minus": 0x2212, "dotlessi": 0x0131, "Lslash": 0x0141, "lslash": 0x0142, "fraction": 0x2044, "nbspace2": 0xA0,
		"hyphenminus": '-', "nonbreakingspace": 0xA0, "softhyphen": 0xAD, "middot": 0xB7,
	})
	return m
}()
