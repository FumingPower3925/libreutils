package metadatascrubber

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	maxOfficeEntries  = 50_000
	maxOfficeXMLBytes = 4 << 20 // 4 MiB cap for reading metadata XML files
)

var (
	minimalOOXMLCore = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"/>`)
	minimalOOXMLApp  = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"/>`)
	minimalOOXMLCust = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/custom-properties"/>`)
	minimalODFMeta   = []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" office:version="1.2"><office:meta/></office:document-meta>`)
)

func detectZIPDocumentFormat(data []byte) Format {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) == 0 || len(zr.File) > maxOfficeEntries {
		return FormatUnknown
	}
	var hasContentTypes, hasWord, hasXL, hasPPT bool
	for _, f := range zr.File {
		switch {
		case f.Name == "mimetype":
			if rc, err := f.Open(); err == nil {
				b, _ := io.ReadAll(io.LimitReader(rc, 256))
				_ = rc.Close()
				switch strings.TrimSpace(string(b)) {
				case "application/vnd.oasis.opendocument.text":
					return FormatODT
				case "application/vnd.oasis.opendocument.spreadsheet":
					return FormatODS
				case "application/vnd.oasis.opendocument.presentation":
					return FormatODP
				}
			}
		case f.Name == "[Content_Types].xml":
			hasContentTypes = true
		case f.Name == "word/document.xml" || strings.HasPrefix(f.Name, "word/"):
			hasWord = true
		case f.Name == "xl/workbook.xml" || strings.HasPrefix(f.Name, "xl/"):
			hasXL = true
		case f.Name == "ppt/presentation.xml" || strings.HasPrefix(f.Name, "ppt/"):
			hasPPT = true
		}
	}
	if hasContentTypes {
		switch {
		case hasWord:
			return FormatDOCX
		case hasXL:
			return FormatXLSX
		case hasPPT:
			return FormatPPTX
		}
	}
	return FormatUnknown
}

func readZIPEntryLimited(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: XML metadata entry %q exceeds size limit", ErrMalformedFile, f.Name)
	}
	return data, nil
}

// --- OOXML (DOCX / XLSX / PPTX) ----------------------------------------------

var ooxmlCoreProps = map[string]xmpPropMeta{
	"creator":        {"Author", "dc:creator"},
	"lastmodifiedby": {"Author", "cp:lastModifiedBy"},
	"title":          {"Document", "dc:title"},
	"subject":        {"Document", "dc:subject"},
	"description":    {"Comment", "dc:description"},
	"keywords":       {"Document", "cp:keywords"},
	"created":        {"Dates", "dcterms:created"},
	"modified":       {"Dates", "dcterms:modified"},
	"lastprinted":    {"Dates", "cp:lastPrinted"},
	"revision":       {"Document", "cp:revision"},
	"category":       {"Document", "cp:category"},
	"contentstatus":  {"Document", "cp:contentStatus"},
	"language":       {"Document", "dc:language"},
}

var ooxmlAppProps = map[string]xmpPropMeta{
	"application":   {"Software", "Application"},
	"appversion":    {"Software", "AppVersion"},
	"company":       {"Author", "Company"},
	"manager":       {"Author", "Manager"},
	"totaltime":     {"Dates", "TotalTime (minutes)"},
	"template":      {"Document", "Template"},
	"hyperlinkbase": {"Document", "HyperlinkBase"},
}

func extractSimpleXMLElements(xmlBytes []byte, mapping map[string]xmpPropMeta, rep *Report) {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
	dec.Strict = false
	var active *xmpPropMeta
	var buf strings.Builder
	for range 16384 {
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if meta, ok := mapping[strings.ToLower(t.Name.Local)]; ok {
				m := meta
				active = &m
				buf.Reset()
			}
		case xml.CharData:
			if active != nil {
				buf.Write(t)
			}
		case xml.EndElement:
			if active != nil {
				if v := strings.TrimSpace(buf.String()); v != "" {
					rep.addEntry(active.category, active.tag, v)
				}
				active = nil
			}
		}
	}
}

func extractOOXMLCustomProps(xmlBytes []byte, rep *Report) {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
	dec.Strict = false
	var propName string
	inProp := false
	var buf strings.Builder
	for range 16384 {
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if strings.EqualFold(t.Name.Local, "property") {
				inProp = true
				propName = ""
				buf.Reset()
				for _, a := range t.Attr {
					if strings.EqualFold(a.Name.Local, "name") {
						propName = a.Value
					}
				}
			}
		case xml.CharData:
			if inProp {
				buf.Write(t)
			}
		case xml.EndElement:
			if strings.EqualFold(t.Name.Local, "property") {
				if v := strings.TrimSpace(buf.String()); v != "" {
					tag := "Custom Property"
					if propName != "" {
						tag = "Custom: " + propName
					}
					rep.addEntry("Document", tag, v)
				}
				inProp = false
			}
		}
	}
}

func scrubOOXML(data []byte, rep *Report) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid Office ZIP container: %w", ErrMalformedFile, err)
	}
	if len(zr.File) > maxOfficeEntries {
		return nil, fmt.Errorf("%w: Office archive has too many entries", ErrMalformedFile)
	}

	replacements := map[string][]byte{}
	dropped := map[string]bool{}
	var droppedThumbs []string
	changed := false

	if zr.Comment != "" {
		rep.removed("ZIP archive comment")
		rep.addEntry("Comment", "ZIP Comment", zr.Comment)
		changed = true
	}

	for _, f := range zr.File {
		if f.Comment != "" {
			rep.removed("ZIP entry comment (%s)", f.Name)
			rep.addEntry("Comment", "ZIP Entry Comment ("+f.Name+")", f.Comment)
			changed = true
		}
		lower := strings.ToLower(f.Name)
		switch {
		case lower == "docprops/core.xml":
			raw, err := readZIPEntryLimited(f, maxOfficeXMLBytes)
			if err != nil {
				return nil, err
			}
			if !bytes.Equal(bytes.TrimSpace(raw), minimalOOXMLCore) {
				extractSimpleXMLElements(raw, ooxmlCoreProps, rep)
				rep.removed("docProps/core.xml")
				replacements[f.Name] = minimalOOXMLCore
				changed = true
			}
		case lower == "docprops/app.xml":
			raw, err := readZIPEntryLimited(f, maxOfficeXMLBytes)
			if err != nil {
				return nil, err
			}
			if !bytes.Equal(bytes.TrimSpace(raw), minimalOOXMLApp) {
				extractSimpleXMLElements(raw, ooxmlAppProps, rep)
				rep.removed("docProps/app.xml")
				replacements[f.Name] = minimalOOXMLApp
				changed = true
			}
		case lower == "docprops/custom.xml":
			raw, err := readZIPEntryLimited(f, maxOfficeXMLBytes)
			if err != nil {
				return nil, err
			}
			if !bytes.Equal(bytes.TrimSpace(raw), minimalOOXMLCust) {
				extractOOXMLCustomProps(raw, rep)
				rep.removed("docProps/custom.xml")
				replacements[f.Name] = minimalOOXMLCust
				changed = true
			}
		case strings.HasPrefix(lower, "docprops/thumbnail."):
			rep.removed("%s", f.Name)
			rep.addEntry("Document", "Document Thumbnail", formatByteSummary("Embedded thumbnail", int(f.UncompressedSize64)))
			dropped[f.Name] = true
			droppedThumbs = append(droppedThumbs, f.Name)
			changed = true
		}
	}

	if !changed {
		return bytes.Clone(data), nil
	}

	// If a thumbnail was dropped, also remove its Relationship from _rels/.rels.
	if len(droppedThumbs) > 0 {
		for _, f := range zr.File {
			if f.Name == "_rels/.rels" {
				if raw, err := readZIPEntryLimited(f, maxOfficeXMLBytes); err == nil {
					if cleaned := stripRelsTargets(raw, droppedThumbs); !bytes.Equal(cleaned, raw) {
						replacements[f.Name] = cleaned
					}
				}
			}
		}
	}

	var out bytes.Buffer
	out.Grow(len(data))
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		if dropped[f.Name] {
			continue
		}
		if repData, ok := replacements[f.Name]; ok {
			hdr := &zip.FileHeader{Name: f.Name, Method: zip.Deflate}
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				return nil, err
			}
			if _, err := w.Write(repData); err != nil {
				return nil, err
			}
			continue
		}
		if f.Comment != "" {
			if err := copyZIPEntryWithoutComment(zw, f); err != nil {
				return nil, err
			}
			continue
		}
		if err := zw.Copy(f); err != nil {
			return nil, fmt.Errorf("%w: copying Office entry %q: %w", ErrMalformedFile, f.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	res := out.Bytes()
	if !verifyZIPPreserved(zr, res, replacements, dropped) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = max(len(data)-len(res), 0)
	if rep.MetadataBytesCleared == 0 && changed {
		rep.MetadataBytesCleared = len(minimalOOXMLCore)
	}
	return res, nil
}

// --- OpenDocument (ODT / ODS / ODP) ------------------------------------------

var odfMetaProps = map[string]xmpPropMeta{
	"creator":          {"Author", "dc:creator"},
	"initial-creator":  {"Author", "meta:initial-creator"},
	"title":            {"Document", "dc:title"},
	"subject":          {"Document", "dc:subject"},
	"description":      {"Comment", "dc:description"},
	"generator":        {"Software", "meta:generator"},
	"creation-date":    {"Dates", "meta:creation-date"},
	"date":             {"Dates", "dc:date"},
	"editing-cycles":   {"Document", "meta:editing-cycles"},
	"editing-duration": {"Dates", "meta:editing-duration"},
	"keyword":          {"Document", "meta:keyword"},
	"printed-by":       {"Author", "meta:printed-by"},
	"print-date":       {"Dates", "meta:print-date"},
}

func extractODFMeta(xmlBytes []byte, rep *Report) {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
	dec.Strict = false
	var active *xmpPropMeta
	var buf strings.Builder
	for range 16384 {
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := strings.ToLower(t.Name.Local)
			if local == "user-defined" {
				name := "meta:user-defined"
				for _, a := range t.Attr {
					if strings.EqualFold(a.Name.Local, "name") && a.Value != "" {
						name = "Custom: " + a.Value
					}
				}
				active = &xmpPropMeta{category: "Document", tag: name}
				buf.Reset()
			} else if meta, ok := odfMetaProps[local]; ok {
				m := meta
				active = &m
				buf.Reset()
			}
		case xml.CharData:
			if active != nil {
				buf.Write(t)
			}
		case xml.EndElement:
			if active != nil {
				if v := strings.TrimSpace(buf.String()); v != "" {
					rep.addEntry(active.category, active.tag, v)
				}
				active = nil
			}
		}
	}
}

func scrubODF(data []byte, rep *Report) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid OpenDocument ZIP container: %w", ErrMalformedFile, err)
	}
	if len(zr.File) > maxOfficeEntries {
		return nil, fmt.Errorf("%w: OpenDocument archive has too many entries", ErrMalformedFile)
	}

	replacements := map[string][]byte{}
	dropped := map[string]bool{}
	changed := false
	var mimeBytes []byte
	var mimeFile *zip.File

	if zr.Comment != "" {
		rep.removed("ZIP archive comment")
		rep.addEntry("Comment", "ZIP Comment", zr.Comment)
		changed = true
	}

	for _, f := range zr.File {
		if f.Comment != "" {
			rep.removed("ZIP entry comment (%s)", f.Name)
			rep.addEntry("Comment", "ZIP Entry Comment ("+f.Name+")", f.Comment)
			changed = true
		}
		switch f.Name {
		case "mimetype":
			mimeFile = f
			b, err := readZIPEntryLimited(f, 256)
			if err != nil {
				return nil, err
			}
			mimeBytes = b
		case "meta.xml":
			raw, err := readZIPEntryLimited(f, maxOfficeXMLBytes)
			if err != nil {
				return nil, err
			}
			if !bytes.Equal(bytes.TrimSpace(raw), minimalODFMeta) {
				extractODFMeta(raw, rep)
				rep.removed("meta.xml")
				replacements[f.Name] = minimalODFMeta
				changed = true
			}
		case "Thumbnails/thumbnail.png":
			rep.removed("Thumbnails/thumbnail.png")
			rep.addEntry("Document", "Document Thumbnail", formatByteSummary("Embedded thumbnail", int(f.UncompressedSize64)))
			dropped[f.Name] = true
			changed = true
		}
	}

	if mimeFile == nil {
		return nil, fmt.Errorf("%w: OpenDocument archive is missing mimetype entry", ErrMalformedFile)
	}
	if !changed {
		return bytes.Clone(data), nil
	}

	if dropped["Thumbnails/thumbnail.png"] {
		for _, f := range zr.File {
			if f.Name == "META-INF/manifest.xml" {
				if raw, err := readZIPEntryLimited(f, maxOfficeXMLBytes); err == nil {
					if cleaned := stripManifestPath(raw, "Thumbnails/thumbnail.png"); !bytes.Equal(cleaned, raw) {
						replacements[f.Name] = cleaned
					}
				}
			}
		}
	}

	var out bytes.Buffer
	out.Grow(len(data))
	zw := zip.NewWriter(&out)

	// Per ODF 1.2 Part 3 Section 3.3, mimetype MUST be the first entry in the
	// ZIP, stored uncompressed (zip.Store) with no extra fields.
	mimeHdr := &zip.FileHeader{Name: "mimetype", Method: zip.Store}
	mw, err := zw.CreateHeader(mimeHdr)
	if err != nil {
		return nil, err
	}
	if _, err := mw.Write(mimeBytes); err != nil {
		return nil, err
	}

	for _, f := range zr.File {
		if f.Name == "mimetype" || dropped[f.Name] {
			continue
		}
		if repData, ok := replacements[f.Name]; ok {
			hdr := &zip.FileHeader{Name: f.Name, Method: zip.Deflate}
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				return nil, err
			}
			if _, err := w.Write(repData); err != nil {
				return nil, err
			}
			continue
		}
		if f.Comment != "" {
			if err := copyZIPEntryWithoutComment(zw, f); err != nil {
				return nil, err
			}
			continue
		}
		if err := zw.Copy(f); err != nil {
			return nil, fmt.Errorf("%w: copying OpenDocument entry %q: %w", ErrMalformedFile, f.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	res := out.Bytes()
	if !verifyZIPPreserved(zr, res, replacements, dropped) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = max(len(data)-len(res), 0)
	if rep.MetadataBytesCleared == 0 && changed {
		rep.MetadataBytesCleared = len(minimalODFMeta)
	}
	return res, nil
}

func copyZIPEntryWithoutComment(zw *zip.Writer, f *zip.File) error {
	raw, err := readZIPEntryLimited(f, 128<<20)
	if err != nil {
		return err
	}
	hdr := f.FileHeader
	hdr.Comment = ""
	w, err := zw.CreateHeader(&hdr)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func stripRelsTargets(raw []byte, targets []string) []byte {
	targetSet := map[string]bool{}
	for _, t := range targets {
		targetSet[strings.ToLower(strings.TrimPrefix(t, "/"))] = true
	}
	return stripXMLMatchingElements(raw, "relationship", "target", targetSet)
}

func stripManifestPath(raw []byte, fullPath string) []byte {
	return stripXMLMatchingElements(raw, "file-entry", "full-path", map[string]bool{strings.ToLower(fullPath): true})
}

func stripXMLMatchingElements(raw []byte, elemLocal, attrLocal string, values map[string]bool) []byte {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false
	var out bytes.Buffer
	out.Grow(len(raw))
	skipDepth := 0
	for {
		start := int(dec.InputOffset())
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return raw
		}
		end := int(dec.InputOffset())
		if skipDepth > 0 {
			switch tok.(type) {
			case xml.StartElement:
				skipDepth++
			case xml.EndElement:
				skipDepth--
			}
			continue
		}
		if se, ok := tok.(xml.StartElement); ok && strings.EqualFold(se.Name.Local, elemLocal) {
			match := false
			for _, a := range se.Attr {
				if strings.EqualFold(a.Name.Local, attrLocal) && values[strings.ToLower(strings.TrimPrefix(a.Value, "/"))] {
					match = true
					break
				}
			}
			if match {
				skipDepth = 1
				continue
			}
		}
		out.Write(raw[start:end])
	}
	return out.Bytes()
}

// verifyZIPPreserved checks that every non-replaced, non-dropped ZIP entry in
// the output matches the input entry's CRC32 and uncompressed size.
func verifyZIPPreserved(in *zip.Reader, outBytes []byte, replaced map[string][]byte, dropped map[string]bool) bool {
	out, err := zip.NewReader(bytes.NewReader(outBytes), int64(len(outBytes)))
	if err != nil {
		return false
	}
	byName := make(map[string]*zip.File, len(out.File))
	for _, f := range out.File {
		byName[f.Name] = f
	}
	for _, f := range in.File {
		if dropped[f.Name] {
			if _, exists := byName[f.Name]; exists {
				return false
			}
			continue
		}
		of, ok := byName[f.Name]
		if !ok {
			return false
		}
		if _, wasReplaced := replaced[f.Name]; wasReplaced {
			continue
		}
		if f.CRC32 != of.CRC32 || f.UncompressedSize64 != of.UncompressedSize64 {
			return false
		}
	}
	return true
}
