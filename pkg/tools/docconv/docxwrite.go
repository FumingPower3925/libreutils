package docconv

import (
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

const (
	nsW    = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	nsR    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	xmlHdr = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

type docxWriter struct {
	b        strings.Builder
	rels     []string
	media    []ooxml.File
	links    map[string]string
	numbers  []int // start of each ordered list, numId = index + 2
	drawings int
	width    int // table width in twentieths of a point
}

func (w *docxWriter) link(url string) string {
	if id, ok := w.links[url]; ok {
		return id
	}
	id := "rIdL" + strconv.Itoa(len(w.links)+1)
	w.links[url] = id
	w.rels = append(w.rels, `<Relationship Id="`+id+`" Type="`+nsR+`/hyperlink" Target="`+ooxml.Escape(url)+`" TargetMode="External"/>`)
	return id
}

// text writes the text of a run, with tabs and line breaks as elements.
func docxText(s string) string {
	var b strings.Builder
	start := 0
	emit := func(end int) {
		if end > start {
			b.WriteString(`<w:t xml:space="preserve">` + ooxml.Escape(s[start:end]) + `</w:t>`)
		}
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\n':
			emit(i)
			b.WriteString("<w:br/>")
			start = i + 1
		case '\t':
			emit(i)
			b.WriteString("<w:tab/>")
			start = i + 1
		case '\r':
			emit(i)
			start = i + 1
		}
	}
	emit(len(s))
	return b.String()
}

func (w *docxWriter) runs(inlines []Inline, forceBold bool) string {
	var b strings.Builder
	for _, in := range inlines {
		if in.Text == "" {
			continue
		}
		var props strings.Builder
		link := safeLink(in.Link)
		if link != "" {
			props.WriteString(`<w:rStyle w:val="Hyperlink"/>`)
		}
		if in.Code {
			props.WriteString(`<w:rFonts w:ascii="Courier New" w:hAnsi="Courier New" w:cs="Courier New"/>`)
		}
		if in.Bold || forceBold {
			props.WriteString("<w:b/>")
		}
		if in.Italic {
			props.WriteString("<w:i/>")
		}
		if in.Underline {
			props.WriteString(`<w:u w:val="single"/>`)
		}
		run := "<w:r>"
		if props.Len() > 0 {
			run += "<w:rPr>" + props.String() + "</w:rPr>"
		}
		run += docxText(in.Text) + "</w:r>"
		if link != "" {
			run = `<w:hyperlink r:id="` + w.link(link) + `" w:history="1">` + run + "</w:hyperlink>"
		}
		b.WriteString(run)
	}
	return b.String()
}

func (w *docxWriter) paragraph(style string, inlines []Inline, extra string, forceBold bool) {
	w.b.WriteString("<w:p>")
	if style != "" || extra != "" {
		w.b.WriteString("<w:pPr>")
		if style != "" {
			w.b.WriteString(`<w:pStyle w:val="` + style + `"/>`)
		}
		w.b.WriteString(extra + "</w:pPr>")
	}
	w.b.WriteString(w.runs(inlines, forceBold) + "</w:p>")
}

func (w *docxWriter) image(img *Image) {
	w.drawings++
	n := strconv.Itoa(w.drawings)
	ext := "png"
	if img.Mime == mimeJPEG {
		ext = "jpeg"
	}
	name := "image" + n + "." + ext
	w.media = append(w.media, ooxml.File{Name: "word/media/" + name, Data: img.Data})
	id := "rIdI" + n
	w.rels = append(w.rels, `<Relationship Id="`+id+`" Type="`+nsR+`/image" Target="media/`+name+`"/>`)
	cx, cy := int64(img.Width)*9525, int64(img.Height)*9525
	if cx > 5486400 {
		cy = cy * 5486400 / cx
		cx = 5486400
	}
	cxs, cys := strconv.FormatInt(cx, 10), strconv.FormatInt(cy, 10)
	w.b.WriteString(`<w:p><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="` + cxs + `" cy="` + cys + `"/><wp:docPr id="` + n + `" name="Picture ` + n + `" descr="` + ooxml.Escape(img.Alt) + `"/>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic><pic:nvPicPr><pic:cNvPr id="0" name="` + name + `"/><pic:cNvPicPr/></pic:nvPicPr>` +
		`<pic:blipFill><a:blip r:embed="` + id + `"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>` +
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` + cxs + `" cy="` + cys + `"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`)
}

func (w *docxWriter) list(b Block, level int) {
	numID := 1
	if b.Kind == Numbered {
		w.numbers = append(w.numbers, max(b.Start, 1))
		numID = len(w.numbers) + 1
	}
	lvl := min(level, 8)
	numPr := `<w:numPr><w:ilvl w:val="` + strconv.Itoa(lvl) + `"/><w:numId w:val="` + strconv.Itoa(numID) + `"/></w:numPr>`
	for _, item := range b.Items {
		rest := item
		var first []Inline
		if len(item) > 0 && item[0].Kind == Paragraph {
			first, rest = item[0].Inlines, item[1:]
		}
		w.paragraph("ListParagraph", first, numPr, false)
		for _, child := range rest {
			switch child.Kind {
			case Bullets, Numbered:
				w.list(child, level+1)
			case Paragraph:
				w.paragraph("ListParagraph", child.Inlines, `<w:ind w:left="`+strconv.Itoa(720*(lvl+1))+`"/>`, false)
			default:
				w.block(child, level+1)
			}
		}
	}
}

func (w *docxWriter) table(b Block) {
	cols := 0
	for _, row := range b.Rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return
	}
	col := strconv.Itoa(w.width / cols)
	w.b.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/><w:tblW w:w="5000" w:type="pct"/><w:tblLook w:val="04A0" w:firstRow="` + map[bool]string{true: "1", false: "0"}[b.Header] + `" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/></w:tblPr><w:tblGrid>`)
	for range cols {
		w.b.WriteString(`<w:gridCol w:w="` + col + `"/>`)
	}
	w.b.WriteString("</w:tblGrid>")
	for i, row := range b.Rows {
		w.b.WriteString("<w:tr>")
		if i == 0 && b.Header {
			w.b.WriteString("<w:trPr><w:tblHeader/></w:trPr>")
		}
		for j := range cols {
			w.b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + col + `" w:type="dxa"/></w:tcPr>`)
			var cell []Inline
			if j < len(row) {
				cell = row[j]
			}
			w.paragraph("", cell, "", i == 0 && b.Header)
			w.b.WriteString("</w:tc>")
		}
		w.b.WriteString("</w:tr>")
	}
	w.b.WriteString("</w:tbl><w:p/>")
}

func (w *docxWriter) block(b Block, level int) {
	switch b.Kind {
	case Heading:
		w.paragraph("Heading"+strconv.Itoa(min(max(b.Level, 1), 6)), b.Inlines, "", false)
	case Paragraph:
		w.paragraph("", b.Inlines, "", false)
	case Code:
		for line := range strings.SplitSeq(strings.ReplaceAll(b.Text, "\r\n", "\n"), "\n") {
			w.paragraph("Code", []Inline{{Text: line}}, "", false)
		}
	case Quote:
		for _, child := range b.Blocks {
			if child.Kind == Paragraph {
				w.paragraph("Quote", child.Inlines, "", false)
			} else {
				w.block(child, level)
			}
		}
	case Bullets, Numbered:
		w.list(b, level)
	case Table:
		w.table(b)
	case Rule:
		w.b.WriteString(`<w:p><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="808080"/></w:pBdr></w:pPr></w:p>`)
	case Picture:
		if b.Image != nil {
			w.image(b.Image)
		}
	}
}

const wordStyles = xmlHdr + `<w:styles xmlns:w="` + nsW + `"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Calibri" w:cs="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/><w:lang w:val="en-US"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="259" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
	`<w:style w:type="character" w:default="1" w:styleId="DefaultParagraphFont"><w:name w:val="Default Paragraph Font"/><w:uiPriority w:val="1"/><w:semiHidden/></w:style>` +
	`<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/><w:uiPriority w:val="99"/><w:semiHidden/><w:tblPr><w:tblInd w:w="0" w:type="dxa"/><w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="40"/><w:szCs w:val="40"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="280" w:after="100"/><w:outlineLvl w:val="1"/></w:pPr><w:rPr><w:b/><w:sz w:val="32"/><w:szCs w:val="32"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="240" w:after="80"/><w:outlineLvl w:val="2"/></w:pPr><w:rPr><w:b/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading4"><w:name w:val="heading 4"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="200" w:after="60"/><w:outlineLvl w:val="3"/></w:pPr><w:rPr><w:b/><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading5"><w:name w:val="heading 5"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="160" w:after="60"/><w:outlineLvl w:val="4"/></w:pPr><w:rPr><w:b/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading6"><w:name w:val="heading 6"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="160" w:after="60"/><w:outlineLvl w:val="5"/></w:pPr><w:rPr><w:b/><w:i/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Quote"><w:name w:val="Quote"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:pBdr><w:left w:val="single" w:sz="18" w:space="8" w:color="A6A6A6"/></w:pBdr><w:spacing w:after="120"/><w:ind w:left="567"/></w:pPr><w:rPr><w:i/><w:color w:val="404040"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Code"><w:name w:val="Code"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr><w:shd w:val="clear" w:color="auto" w:fill="F2F2F2"/><w:spacing w:after="0" w:line="240" w:lineRule="auto"/></w:pPr><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New" w:cs="Courier New"/><w:sz w:val="19"/><w:szCs w:val="19"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="ListParagraph"><w:name w:val="List Paragraph"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr><w:spacing w:after="60"/><w:ind w:left="720"/></w:pPr></w:style>` +
	`<w:style w:type="character" w:styleId="Hyperlink"><w:name w:val="Hyperlink"/><w:basedOn w:val="DefaultParagraphFont"/><w:uiPriority w:val="99"/><w:unhideWhenUsed/><w:rPr><w:color w:val="0563C1"/><w:u w:val="single"/></w:rPr></w:style>` +
	`<w:style w:type="table" w:styleId="TableGrid"><w:name w:val="Table Grid"/><w:basedOn w:val="TableNormal"/><w:uiPriority w:val="39"/><w:pPr><w:spacing w:after="0" w:line="240" w:lineRule="auto"/></w:pPr><w:tblPr><w:tblBorders><w:top w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:left w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:bottom w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:right w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:insideH w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:insideV w:val="single" w:sz="4" w:space="0" w:color="808080"/></w:tblBorders></w:tblPr></w:style></w:styles>`

func numberingXML(starts []int) string {
	var b strings.Builder
	b.WriteString(xmlHdr + `<w:numbering xmlns:w="` + nsW + `">`)
	for abs, fmtName := range []string{"bullet", "decimal"} {
		b.WriteString(`<w:abstractNum w:abstractNumId="` + strconv.Itoa(abs) + `"><w:multiLevelType w:val="hybridMultilevel"/>`)
		for l := range 9 {
			text := "•"
			if fmtName == "decimal" {
				text = "%" + strconv.Itoa(l+1) + "."
			}
			n := strconv.Itoa(l)
			b.WriteString(`<w:lvl w:ilvl="` + n + `"><w:start w:val="1"/><w:numFmt w:val="` + fmtName + `"/><w:lvlText w:val="` + text + `"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="` + strconv.Itoa(720*(l+1)) + `" w:hanging="360"/></w:pPr></w:lvl>`)
		}
		b.WriteString("</w:abstractNum>")
	}
	b.WriteString(`<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`)
	for i, start := range starts {
		b.WriteString(`<w:num w:numId="` + strconv.Itoa(i+2) + `"><w:abstractNumId w:val="1"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="` + strconv.Itoa(start) + `"/></w:lvlOverride></w:num>`)
	}
	b.WriteString("</w:numbering>")
	return b.String()
}

// WriteDOCX writes a document as a Word file.
func WriteDOCX(doc *Document, opt Options) ([]byte, error) {
	out, err := writeDOCX(doc, opt)
	return out, err
}

func writeDOCX(doc *Document, opt Options) ([]byte, error) {
	w := &docxWriter{links: map[string]string{}, width: 9026}
	pgW, pgH := 11906, 16838
	if opt.PageSize == "letter" {
		pgW, pgH, w.width = 12240, 15840, 9360
	}
	w.b.WriteString(xmlHdr + `<w:document xmlns:w="` + nsW + `" xmlns:r="` + nsR + `" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><w:body>`)
	for _, b := range doc.Blocks {
		w.block(b, 0)
	}
	w.b.WriteString(`<w:sectPr><w:pgSz w:w="` + strconv.Itoa(pgW) + `" w:h="` + strconv.Itoa(pgH) + `"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`)

	rels := xmlHdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rIdS" Type="` + nsR + `/styles" Target="styles.xml"/><Relationship Id="rIdN" Type="` + nsR + `/numbering" Target="numbering.xml"/>` + strings.Join(w.rels, "") + `</Relationships>`
	types := xmlHdr + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Default Extension="jpeg" ContentType="image/jpeg"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/><Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>`
	root := xmlHdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + nsR + `/officeDocument" Target="word/document.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`
	core := xmlHdr + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + ooxml.Escape(doc.Title) + `</dc:title><dc:creator>` + ooxml.Escape(doc.Author) + `</dc:creator></cp:coreProperties>`
	files := []ooxml.File{
		{Name: "[Content_Types].xml", Data: []byte(types)},
		{Name: "_rels/.rels", Data: []byte(root)},
		{Name: "word/document.xml", Data: []byte(w.b.String())},
		{Name: "word/styles.xml", Data: []byte(wordStyles)},
		{Name: "word/numbering.xml", Data: []byte(numberingXML(w.numbers))},
		{Name: "word/_rels/document.xml.rels", Data: []byte(rels)},
		{Name: "docProps/core.xml", Data: []byte(core)},
	}
	data, err := ooxml.Write(append(files, w.media...), opt.Store)
	return data, err
}
