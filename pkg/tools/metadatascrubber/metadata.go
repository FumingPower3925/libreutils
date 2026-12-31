package metadatascrubber

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	// maxEntryValueRunes bounds the length of one decoded metadata value in Report.Entries.
	maxEntryValueRunes = 240
	// maxDecompressedMetaBytes caps zlib-decompressed metadata (PNG zTXt/iTXt, PDF FlateDecode XMP)
	// to defend against decompression bombs.
	maxDecompressedMetaBytes = 256 << 10
)

// MetadataEntry describes one decoded metadata field that was removed or
// intentionally preserved during scrubbing.
type MetadataEntry struct {
	Category string `json:"category"`
	Tag      string `json:"tag"`
	Value    string `json:"value"`
}

// cleanMetaValue strips control characters and caps length for safe display.
func cleanMetaValue(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\x00", ""))
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(min(len(s), maxEntryValueRunes*2))
	runes := 0
	prevSpace := false
	for _, r := range s {
		if r == utf8.RuneError {
			continue
		}
		if r < 0x20 || r == 0x7F {
			if r == '\t' || r == '\n' || r == '\r' {
				if !prevSpace {
					b.WriteByte(' ')
					prevSpace = true
					runes++
				}
			}
			continue
		}
		prevSpace = r == ' '
		if runes >= maxEntryValueRunes {
			b.WriteString("…")
			break
		}
		b.WriteRune(r)
		runes++
	}
	return strings.TrimSpace(b.String())
}

func formatByteSummary(label string, size int) string {
	return fmt.Sprintf("%s (%s)", label, formatCompactBytes(size))
}

func formatCompactBytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
	}
}

func orientationDesc(v int) string {
	switch v {
	case 2:
		return "2 (Mirror horizontal)"
	case 3:
		return "3 (Rotate 180°)"
	case 4:
		return "4 (Mirror vertical)"
	case 5:
		return "5 (Mirror horizontal + Rotate 270° CW)"
	case 6:
		return "6 (Rotate 90° CW)"
	case 7:
		return "7 (Mirror horizontal + Rotate 90° CW)"
	case 8:
		return "8 (Rotate 270° CW)"
	default:
		return strconv.Itoa(v)
	}
}

func safeZlibDecompress(data []byte, limit int64) ([]byte, bool) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	defer zr.Close()
	out, err := io.ReadAll(io.LimitReader(zr, limit+1))
	if err != nil || int64(len(out)) > limit {
		return nil, false
	}
	return out, true
}

func decodeUTF16(b []byte, order binary.ByteOrder) string {
	n := len(b) / 2
	if n == 0 {
		return ""
	}
	u16 := make([]uint16, 0, n)
	for i := range n {
		v := order.Uint16(b[2*i : 2*i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func decodeLatin1(b []byte) string {
	var out strings.Builder
	out.Grow(len(b))
	for _, c := range b {
		if c == 0 {
			break
		}
		out.WriteRune(rune(c))
	}
	return out.String()
}

// --- EXIF / TIFF decoder ------------------------------------------------------

// extractEXIF parses IFD0, ExifIFD, GPSIFD and IFD1 thumbnail metadata from a
// TIFF structure and records exact human-readable entries on rep.
func extractEXIF(tiff []byte, rep *Report, skipOrientation bool) {
	if len(tiff) < 8 {
		return
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return
	}
	ifd0 := uint64(order.Uint32(tiff[4:8]))
	visited := map[uint64]bool{}
	var exifOff, gpsOff uint64

	nextIFD := walkEXIFIFD(tiff, order, ifd0, visited, func(tag, typ uint16, count uint32, valBytes []byte) {
		switch tag {
		case exifOrientationTag:
			if !skipOrientation && typ == exifTypeShort && count == 1 && len(valBytes) >= 2 {
				if v := int(order.Uint16(valBytes[:2])); v >= 1 && v <= 8 {
					rep.addEntry("Camera", "Orientation", orientationDesc(v))
				}
			}
		case 0x010E:
			rep.addEntry("Comment", "ImageDescription", decodeEXIFASCII(valBytes))
		case 0x010F:
			rep.addEntry("Camera", "Make", decodeEXIFASCII(valBytes))
		case 0x0110:
			rep.addEntry("Camera", "Model", decodeEXIFASCII(valBytes))
		case 0x0131:
			rep.addEntry("Software", "Software", decodeEXIFASCII(valBytes))
		case 0x0132:
			rep.addEntry("Dates", "DateTime", decodeEXIFASCII(valBytes))
		case 0x013B:
			rep.addEntry("Author", "Artist", decodeEXIFASCII(valBytes))
		case 0x013C:
			rep.addEntry("Software", "HostComputer", decodeEXIFASCII(valBytes))
		case 0x8298:
			rep.addEntry("Author", "Copyright", decodeEXIFASCII(valBytes))
		case 0x02BC: // XMP embedded in TIFF
			extractXMP(valBytes, rep)
		case 0x83BB: // IPTC embedded in TIFF
			extractIPTC(valBytes, rep)
		case 0x8769:
			if v, ok := exifUint32(order, typ, count, valBytes); ok {
				exifOff = uint64(v)
			}
		case 0x8825:
			if v, ok := exifUint32(order, typ, count, valBytes); ok {
				gpsOff = uint64(v)
			}
		}
	})

	if exifOff != 0 {
		walkEXIFIFD(tiff, order, exifOff, visited, func(tag, typ uint16, count uint32, valBytes []byte) {
			switch tag {
			case 0x9003:
				rep.addEntry("Dates", "DateTimeOriginal", decodeEXIFASCII(valBytes))
			case 0x9004:
				rep.addEntry("Dates", "DateTimeDigitized", decodeEXIFASCII(valBytes))
			case 0x9010:
				rep.addEntry("Dates", "OffsetTime", decodeEXIFASCII(valBytes))
			case 0x9011:
				rep.addEntry("Dates", "OffsetTimeOriginal", decodeEXIFASCII(valBytes))
			case 0x9012:
				rep.addEntry("Dates", "OffsetTimeDigitized", decodeEXIFASCII(valBytes))
			case 0x9286:
				rep.addEntry("Comment", "UserComment", decodeEXIFUserComment(valBytes, order))
			case 0xA420:
				rep.addEntry("Camera", "ImageUniqueID", decodeEXIFASCII(valBytes))
			case 0xA430:
				rep.addEntry("Author", "CameraOwnerName", decodeEXIFASCII(valBytes))
			case 0xA431:
				rep.addEntry("Camera", "BodySerialNumber", decodeEXIFASCII(valBytes))
			case 0xA433:
				rep.addEntry("Camera", "LensMake", decodeEXIFASCII(valBytes))
			case 0xA434:
				rep.addEntry("Camera", "LensModel", decodeEXIFASCII(valBytes))
			case 0xA435:
				rep.addEntry("Camera", "LensSerialNumber", decodeEXIFASCII(valBytes))
			}
		})
	}

	if gpsOff != 0 {
		extractGPSIFD(tiff, order, gpsOff, visited, rep)
	}

	// IFD1 often carries an embedded JPEG thumbnail.
	if nextIFD != 0 {
		var thumbLen uint32
		walkEXIFIFD(tiff, order, nextIFD, visited, func(tag, typ uint16, count uint32, valBytes []byte) {
			if tag == 0x0202 { // JPEGInterchangeFormatLength
				if v, ok := exifUint32(order, typ, count, valBytes); ok {
					thumbLen = v
				}
			}
		})
		if thumbLen > 0 {
			rep.addEntry("Camera", "Embedded Thumbnail", formatByteSummary("Embedded thumbnail", int(thumbLen)))
		}
	}
}

func extractGPSIFD(tiff []byte, order binary.ByteOrder, gpsOff uint64, visited map[uint64]bool, rep *Report) {
	var latRef, lonRef, dateStamp, areaInfo, procMethod string
	var latVal, lonVal, altVal float64
	var hasLat, hasLon, hasAlt bool
	var altBelow bool
	var gpsTime string

	walkEXIFIFD(tiff, order, gpsOff, visited, func(tag, typ uint16, count uint32, valBytes []byte) {
		switch tag {
		case 0x0001:
			latRef = strings.ToUpper(decodeEXIFASCII(valBytes))
		case 0x0002:
			if v, ok := exifDMS(order, typ, count, valBytes); ok {
				latVal, hasLat = v, true
			}
		case 0x0003:
			lonRef = strings.ToUpper(decodeEXIFASCII(valBytes))
		case 0x0004:
			if v, ok := exifDMS(order, typ, count, valBytes); ok {
				lonVal, hasLon = v, true
			}
		case 0x0005:
			if len(valBytes) >= 1 && valBytes[0] == 1 {
				altBelow = true
			}
		case 0x0006:
			if v, ok := exifRational(order, typ, count, valBytes); ok {
				altVal, hasAlt = v, true
			}
		case 0x0007:
			if h, m, s, ok := exifThreeRationals(order, typ, count, valBytes); ok {
				gpsTime = fmt.Sprintf("%02d:%02d:%02d UTC", int(h), int(m), int(s))
			}
		case 0x001B:
			procMethod = decodeEXIFUserComment(valBytes, order)
		case 0x001C:
			areaInfo = decodeEXIFUserComment(valBytes, order)
		case 0x001D:
			dateStamp = decodeEXIFASCII(valBytes)
		}
	})

	switch {
	case hasLat && hasLon:
		if latRef != "N" && latRef != "S" {
			latRef = "N"
		}
		if lonRef != "E" && lonRef != "W" {
			lonRef = "E"
		}
		rep.addEntry("GPS", "GPS Coordinates", fmt.Sprintf("%.6f° %s, %.6f° %s", math.Abs(latVal), latRef, math.Abs(lonVal), lonRef))
	case hasLat:
		rep.addEntry("GPS", "GPS Latitude", fmt.Sprintf("%.6f° %s", math.Abs(latVal), latRef))
	case hasLon:
		rep.addEntry("GPS", "GPS Longitude", fmt.Sprintf("%.6f° %s", math.Abs(lonVal), lonRef))
	case latRef != "" || lonRef != "":
		rep.addEntry("GPS", "GPS Reference", strings.TrimSpace(latRef+" "+lonRef))
	}
	if hasAlt {
		rel := "above sea level"
		if altBelow {
			rel = "below sea level"
		}
		rep.addEntry("GPS", "GPS Altitude", fmt.Sprintf("%.1f m %s", altVal, rel))
	}
	switch {
	case dateStamp != "" && gpsTime != "":
		rep.addEntry("GPS", "GPS Timestamp", strings.ReplaceAll(dateStamp, ":", "-")+" "+gpsTime)
	case dateStamp != "":
		rep.addEntry("GPS", "GPS Date", strings.ReplaceAll(dateStamp, ":", "-"))
	case gpsTime != "":
		rep.addEntry("GPS", "GPS Time", gpsTime)
	}
	if areaInfo != "" {
		rep.addEntry("GPS", "GPS Area", areaInfo)
	}
	if procMethod != "" {
		rep.addEntry("GPS", "GPS Method", procMethod)
	}
}

func walkEXIFIFD(tiff []byte, order binary.ByteOrder, off uint64, visited map[uint64]bool, visit func(tag, typ uint16, count uint32, valBytes []byte)) uint64 {
	if off < 8 || off+2 > uint64(len(tiff)) || visited[off] {
		return 0
	}
	visited[off] = true
	count := int(order.Uint16(tiff[off : off+2]))
	limit := min(count, maxIFDEntries)
	base := int(off) + 2
	for i := range limit {
		pos := base + 12*i
		if pos+12 > len(tiff) {
			return 0
		}
		tag := order.Uint16(tiff[pos : pos+2])
		typ := order.Uint16(tiff[pos+2 : pos+4])
		cnt := order.Uint32(tiff[pos+4 : pos+8])
		unit := exifTypeSize(typ)
		if unit == 0 {
			continue
		}
		total := uint64(cnt) * uint64(unit)
		if total > uint64(len(tiff)) {
			continue
		}
		var valBytes []byte
		if total <= 4 {
			valBytes = tiff[pos+8 : pos+8+int(total)]
		} else {
			valOff := uint64(order.Uint32(tiff[pos+8 : pos+12]))
			if valOff > uint64(len(tiff)) || total > uint64(len(tiff))-valOff {
				continue
			}
			valBytes = tiff[valOff : valOff+total]
		}
		visit(tag, typ, cnt, valBytes)
	}
	nextPos := base + 12*count
	if count <= maxIFDEntries && nextPos+4 <= len(tiff) {
		return uint64(order.Uint32(tiff[nextPos : nextPos+4]))
	}
	return 0
}

func exifTypeSize(typ uint16) int {
	switch typ {
	case 1, 2, 6, 7: // BYTE, ASCII, SBYTE, UNDEFINED
		return 1
	case 3, 8: // SHORT, SSHORT
		return 2
	case 4, 9, 11: // LONG, SLONG, FLOAT
		return 4
	case 5, 10, 12: // RATIONAL, SRATIONAL, DOUBLE
		return 8
	default:
		return 0
	}
}

func exifUint32(order binary.ByteOrder, typ uint16, count uint32, b []byte) (uint32, bool) {
	if count != 1 {
		return 0, false
	}
	switch typ {
	case 3:
		if len(b) >= 2 {
			return uint32(order.Uint16(b[:2])), true
		}
	case 4:
		if len(b) >= 4 {
			return order.Uint32(b[:4]), true
		}
	}
	return 0, false
}

func exifRational(order binary.ByteOrder, typ uint16, count uint32, b []byte) (float64, bool) {
	if count < 1 || len(b) < 8 || (typ != 5 && typ != 10) {
		return 0, false
	}
	if typ == 10 {
		num := int32(order.Uint32(b[0:4]))
		den := int32(order.Uint32(b[4:8]))
		if den == 0 {
			return 0, false
		}
		return float64(num) / float64(den), true
	}
	num := order.Uint32(b[0:4])
	den := order.Uint32(b[4:8])
	if den == 0 {
		return 0, false
	}
	return float64(num) / float64(den), true
}

func exifThreeRationals(order binary.ByteOrder, typ uint16, count uint32, b []byte) (a, m, s float64, ok bool) {
	if count < 3 || len(b) < 24 || (typ != 5 && typ != 10) {
		return 0, 0, 0, false
	}
	var ok1, ok2, ok3 bool
	a, ok1 = exifRational(order, typ, 1, b[0:8])
	m, ok2 = exifRational(order, typ, 1, b[8:16])
	s, ok3 = exifRational(order, typ, 1, b[16:24])
	return a, m, s, ok1 && ok2 && ok3
}

func exifDMS(order binary.ByteOrder, typ uint16, count uint32, b []byte) (float64, bool) {
	d, m, s, ok := exifThreeRationals(order, typ, count, b)
	if !ok {
		return 0, false
	}
	v := d + m/60.0 + s/3600.0
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 180 {
		return 0, false
	}
	return v, true
}

func decodeEXIFASCII(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	if utf8.Valid(b) {
		return string(b)
	}
	return decodeLatin1(b)
}

func decodeEXIFUserComment(b []byte, order binary.ByteOrder) string {
	if len(b) < 8 {
		return decodeEXIFASCII(b)
	}
	prefix := b[:8]
	body := b[8:]
	switch {
	case bytes.HasPrefix(prefix, []byte("ASCII\x00")):
		return decodeEXIFASCII(body)
	case bytes.HasPrefix(prefix, []byte("UNICODE\x00")):
		if len(body) >= 2 && body[0] == 0xFE && body[1] == 0xFF {
			return decodeUTF16(body[2:], binary.BigEndian)
		}
		if len(body) >= 2 && body[0] == 0xFF && body[1] == 0xFE {
			return decodeUTF16(body[2:], binary.LittleEndian)
		}
		return decodeUTF16(body, order)
	case bytes.Equal(prefix, make([]byte, 8)):
		return decodeEXIFASCII(body)
	default:
		return decodeEXIFASCII(b)
	}
}

// --- XMP decoder --------------------------------------------------------------

type xmpPropMeta struct {
	category string
	tag      string
}

var xmpKnownProps = map[string]xmpPropMeta{
	"dc:title":                  {"Document", "dc:title"},
	"dc:creator":                {"Author", "dc:creator"},
	"dc:description":            {"Comment", "dc:description"},
	"dc:subject":                {"XMP", "dc:subject"},
	"dc:rights":                 {"Author", "dc:rights"},
	"dc:publisher":              {"Author", "dc:publisher"},
	"xmp:creatortool":           {"Software", "xmp:CreatorTool"},
	"xmp:createdate":            {"Dates", "xmp:CreateDate"},
	"xmp:modifydate":            {"Dates", "xmp:ModifyDate"},
	"xmp:metadatadate":          {"Dates", "xmp:MetadataDate"},
	"xmp:label":                 {"XMP", "xmp:Label"},
	"photoshop:city":            {"GPS", "photoshop:City"},
	"photoshop:state":           {"GPS", "photoshop:State"},
	"photoshop:country":         {"GPS", "photoshop:Country"},
	"photoshop:credit":          {"Author", "photoshop:Credit"},
	"photoshop:source":          {"Author", "photoshop:Source"},
	"photoshop:authorsposition": {"Author", "photoshop:AuthorsPosition"},
	"photoshop:headline":        {"Document", "photoshop:Headline"},
	"photoshop:datecreated":     {"Dates", "photoshop:DateCreated"},
	"pdf:producer":              {"Software", "pdf:Producer"},
	"pdf:keywords":              {"Document", "pdf:Keywords"},
	"tiff:make":                 {"Camera", "tiff:Make"},
	"tiff:model":                {"Camera", "tiff:Model"},
	"tiff:software":             {"Software", "tiff:Software"},
	"tiff:artist":               {"Author", "tiff:Artist"},
	"tiff:copyright":            {"Author", "tiff:Copyright"},
	"exif:gpslatitude":          {"GPS", "exif:GPSLatitude"},
	"exif:gpslongitude":         {"GPS", "exif:GPSLongitude"},
	"exif:gpsaltitude":          {"GPS", "exif:GPSAltitude"},
	"exif:datetimeoriginal":     {"Dates", "exif:DateTimeOriginal"},
	"exif:usercomment":          {"Comment", "exif:UserComment"},
	"iptc4xmpcore:location":     {"GPS", "Iptc4xmpCore:Location"},
	"iptc4xmpcore:countrycode":  {"GPS", "Iptc4xmpCore:CountryCode"},
	"aux:lens":                  {"Camera", "aux:Lens"},
	"aux:serialnumber":          {"Camera", "aux:SerialNumber"},
	"xmpmm:documentid":          {"XMP", "xmpMM:DocumentID"},
	"xmpmm:instanceid":          {"XMP", "xmpMM:InstanceID"},
	"xmpmm:originaldocumentid":  {"XMP", "xmpMM:OriginalDocumentID"},
}

func xmpQName(name xml.Name) string {
	if name.Space != "" {
		return strings.ToLower(name.Space + ":" + name.Local)
	}
	return strings.ToLower(name.Local)
}

// extractXMP extracts key human-readable properties from an XMP XML packet
// using a non-reflecting streaming token walk (TinyGo-safe).
func extractXMP(xmlData []byte, rep *Report) {
	trimmed := bytes.TrimSpace(xmlData)
	if len(trimmed) == 0 {
		return
	}
	before := len(rep.Entries)

	dec := xml.NewDecoder(bytes.NewReader(trimmed))
	dec.Strict = false

	var active *xmpPropMeta
	activeDepth := 0
	depth := 0
	var vals []string
	var cur strings.Builder

	const maxTokens = 16384
	for range maxTokens {
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			for _, attr := range t.Attr {
				if meta, ok := xmpKnownProps[xmpQName(attr.Name)]; ok {
					rep.addEntry(meta.category, meta.tag, attr.Value)
				}
			}
			if active == nil {
				if meta, ok := xmpKnownProps[xmpQName(t.Name)]; ok {
					m := meta
					active = &m
					activeDepth = depth
					vals = vals[:0]
					cur.Reset()
				}
			} else if strings.EqualFold(t.Name.Local, "li") {
				cur.Reset()
			}
		case xml.CharData:
			if active != nil {
				cur.Write(t)
			}
		case xml.EndElement:
			if active != nil {
				if strings.EqualFold(t.Name.Local, "li") {
					if v := strings.TrimSpace(cur.String()); v != "" {
						vals = append(vals, v)
					}
					cur.Reset()
				}
				if depth == activeDepth {
					if v := strings.TrimSpace(cur.String()); v != "" {
						vals = append(vals, v)
					}
					if len(vals) > 0 {
						rep.addEntry(active.category, active.tag, strings.Join(vals, ", "))
					}
					active = nil
				}
			}
			if depth > 0 {
				depth--
			}
		}
	}

	if len(rep.Entries) == before {
		rep.addEntry("XMP", "XMP Packet", formatByteSummary("XMP metadata", len(trimmed)))
	}
}

// --- IPTC IIM decoder ---------------------------------------------------------

var iptcDatasetMeta = map[byte]xmpPropMeta{
	5:   {"Document", "IPTC ObjectName"},
	25:  {"IPTC", "IPTC Keywords"},
	55:  {"Dates", "IPTC DateCreated"},
	80:  {"Author", "IPTC By-line"},
	85:  {"Author", "IPTC By-line Title"},
	90:  {"GPS", "IPTC City"},
	92:  {"GPS", "IPTC Sub-location"},
	95:  {"GPS", "IPTC Province/State"},
	100: {"GPS", "IPTC Country Code"},
	101: {"GPS", "IPTC Country"},
	105: {"Document", "IPTC Headline"},
	110: {"Author", "IPTC Credit"},
	115: {"Author", "IPTC Source"},
	116: {"Author", "IPTC Copyright"},
	118: {"Author", "IPTC Contact"},
	120: {"Comment", "IPTC Caption"},
	122: {"Author", "IPTC Writer"},
}

// extractIPTC parses either a Photoshop APP13 8BIM block or raw IPTC IIM records.
func extractIPTC(data []byte, rep *Report) {
	before := len(rep.Entries)
	if bytes.HasPrefix(data, []byte("Photoshop 3.0\x00")) {
		parsePhotoshopIRB(data[len("Photoshop 3.0\x00"):], rep)
	} else {
		parseIPTCIIM(data, rep)
	}
	if len(rep.Entries) == before && len(data) > 0 {
		rep.addEntry("IPTC", "IPTC / Photoshop", formatByteSummary("IPTC block", len(data)))
	}
}

func parsePhotoshopIRB(b []byte, rep *Report) {
	for pos := 0; pos+12 <= len(b); {
		if string(b[pos:pos+4]) != "8BIM" {
			break
		}
		resID := binary.BigEndian.Uint16(b[pos+4 : pos+6])
		nameLen := int(b[pos+6])
		namePad := 1 + nameLen
		if namePad%2 == 1 {
			namePad++
		}
		sizePos := pos + 6 + namePad
		if sizePos+4 > len(b) {
			break
		}
		size := int(binary.BigEndian.Uint32(b[sizePos : sizePos+4]))
		dataStart := sizePos + 4
		if size < 0 || size > len(b)-dataStart {
			break
		}
		if resID == 0x0404 { // IPTC-NAA record
			parseIPTCIIM(b[dataStart:dataStart+size], rep)
		}
		pos = dataStart + size
		if size%2 == 1 && pos < len(b) {
			pos++
		}
	}
}

func parseIPTCIIM(b []byte, rep *Report) {
	for pos := 0; pos+5 <= len(b); {
		if b[pos] != 0x1C {
			pos++
			continue
		}
		rec := b[pos+1]
		dataset := b[pos+2]
		size := int(binary.BigEndian.Uint16(b[pos+3 : pos+5]))
		pos += 5
		if size&0x8000 != 0 {
			// Extended dataset length: lower 15 bits give byte count of length field.
			extLen := size & 0x7FFF
			if extLen == 0 || extLen > 4 || pos+extLen > len(b) {
				break
			}
			size = 0
			for i := range extLen {
				size = size<<8 | int(b[pos+i])
			}
			pos += extLen
		}
		if size < 0 || size > len(b)-pos {
			break
		}
		val := b[pos : pos+size]
		pos += size
		if rec == 2 {
			if meta, ok := iptcDatasetMeta[dataset]; ok {
				rep.addEntry(meta.category, meta.tag, decodeEXIFASCII(val))
			}
		}
	}
}

// --- PNG text & time decoders -------------------------------------------------

func extractPNGChunkMeta(kind string, payload []byte, rep *Report) {
	switch kind {
	case "tEXt":
		i := bytes.IndexByte(payload, 0)
		if i <= 0 || i > 79 {
			return
		}
		key := string(payload[:i])
		val := decodeEXIFASCII(payload[i+1:])
		recordPNGText(key, val, rep)
	case "zTXt":
		i := bytes.IndexByte(payload, 0)
		if i <= 0 || i > 79 || i+2 > len(payload) {
			return
		}
		key := string(payload[:i])
		if payload[i+1] != 0 {
			rep.addEntry("Container", key, formatByteSummary("Compressed text", len(payload)-i-2))
			return
		}
		raw, ok := safeZlibDecompress(payload[i+2:], maxDecompressedMetaBytes)
		if !ok {
			rep.addEntry("Container", key, formatByteSummary("Compressed text", len(payload)-i-2))
			return
		}
		recordPNGText(key, decodeEXIFASCII(raw), rep)
	case "iTXt":
		i := bytes.IndexByte(payload, 0)
		if i <= 0 || i > 79 || i+3 > len(payload) {
			return
		}
		key := string(payload[:i])
		compFlag := payload[i+1]
		compMethod := payload[i+2]
		rest := payload[i+3:]
		// Skip language tag\0 and translated keyword\0.
		j := bytes.IndexByte(rest, 0)
		if j < 0 {
			return
		}
		rest = rest[j+1:]
		k := bytes.IndexByte(rest, 0)
		if k < 0 {
			return
		}
		rest = rest[k+1:]
		var valBytes []byte
		if compFlag == 1 {
			if compMethod != 0 {
				rep.addEntry("Container", key, formatByteSummary("Compressed iTXt", len(rest)))
				return
			}
			raw, ok := safeZlibDecompress(rest, maxDecompressedMetaBytes)
			if !ok {
				rep.addEntry("Container", key, formatByteSummary("Compressed iTXt", len(rest)))
				return
			}
			valBytes = raw
		} else {
			valBytes = rest
		}
		recordPNGText(key, string(valBytes), rep)
	case "tIME":
		if len(payload) == 7 {
			yr := binary.BigEndian.Uint16(payload[0:2])
			rep.addEntry("Dates", "tIME (Last Modified)", fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d UTC",
				yr, payload[2], payload[3], payload[4], payload[5], payload[6]))
		}
	case "eXIf":
		extractEXIF(payload, rep, true)
	}
}

func recordPNGText(key, val string, rep *Report) {
	if key == "XML:com.adobe.xmp" {
		extractXMP([]byte(val), rep)
		return
	}
	cat := "Container"
	switch strings.ToLower(key) {
	case "author", "copyright":
		cat = "Author"
	case "software", "source":
		cat = "Software"
	case "creation time":
		cat = "Dates"
	case "comment", "description", "parameters", "prompt", "workflow":
		cat = "Comment"
	case "title":
		cat = "Document"
	}
	rep.addEntry(cat, key, val)
}

// --- MP4 / MOV / M4A atom decoders --------------------------------------------

const mp4EpochOffset = 2082844800 // seconds between 1904-01-01 and 1970-01-01

func formatMP4Timestamp(secs uint64) string {
	if secs == 0 || secs < mp4EpochOffset {
		return ""
	}
	unix := int64(secs - mp4EpochOffset)
	if unix < 0 || unix > 4102444800 { // up to year 2100
		return ""
	}
	return time.Unix(unix, 0).UTC().Format("2006-01-02 15:04:05 UTC")
}

var mp4AtomMeta = map[string]xmpPropMeta{
	"\xa9nam": {"Document", "Title (©nam)"},
	"\xa9ART": {"Author", "Artist (©ART)"},
	"\xa9alb": {"Audio", "Album (©alb)"},
	"\xa9day": {"Dates", "Date (©day)"},
	"\xa9too": {"Software", "Encoder (©too)"},
	"\xa9cmt": {"Comment", "Comment (©cmt)"},
	"\xa9xyz": {"GPS", "GPS Location (©xyz)"},
	"\xa9wrt": {"Author", "Composer (©wrt)"},
	"\xa9gen": {"Audio", "Genre (©gen)"},
	"\xa9enc": {"Software", "Encoded By (©enc)"},
	"\xa9mak": {"Camera", "Camera Make (©mak)"},
	"\xa9mod": {"Camera", "Camera Model (©mod)"},
	"\xa9swr": {"Software", "Software (©swr)"},
	"aART":    {"Author", "Album Artist (aART)"},
	"desc":    {"Comment", "Description (desc)"},
	"ldes":    {"Comment", "Long Description (ldes)"},
	"cprt":    {"Author", "Copyright (cprt)"},
	"purd":    {"Dates", "Purchase Date (purd)"},
	"apID":    {"Author", "Account ID (apID)"},
	"ownr":    {"Author", "Owner (ownr)"},
}

func extractMP4MetaContainer(data []byte, body span, depth int, rep *Report) {
	if depth > 8 || body.len() < 8 {
		return
	}
	for pos := body.start; pos+8 <= body.end; {
		b, err := readMP4Box(data, pos, body.end)
		if err != nil {
			return
		}
		pos = b.end
		inner := span{b.start + b.header, b.end}
		switch b.kind {
		case "meta":
			// ISO meta is a FullBox (4-byte version/flags); QuickTime meta sometimes omits them.
			if inner.len() >= 12 {
				if _, err := readMP4Box(data, inner.start+4, inner.end); err == nil {
					extractMP4MetaContainer(data, span{inner.start + 4, inner.end}, depth+1, rep)
					continue
				}
			}
			extractMP4MetaContainer(data, inner, depth+1, rep)
		case "ilst", "udta":
			extractMP4MetaContainer(data, inner, depth+1, rep)
		case "XMP_":
			extractXMP(data[inner.start:inner.end], rep)
		case "covr":
			rep.addEntry("Audio", "Cover Art (covr)", formatByteSummary("Embedded cover art", inner.len()))
		case "----":
			extractMP4Freeform(data, inner, rep)
		default:
			if meta, ok := mp4AtomMeta[b.kind]; ok {
				val := decodeMP4AtomValue(data, inner)
				if val != "" {
					if b.kind == "\xa9xyz" {
						val = formatISO6709(val)
					}
					rep.addEntry(meta.category, meta.tag, val)
				}
			}
		}
	}
}

func extractMP4Freeform(data []byte, inner span, rep *Report) {
	var name, val string
	for pos := inner.start; pos+8 <= inner.end; {
		b, err := readMP4Box(data, pos, inner.end)
		if err != nil {
			break
		}
		pos = b.end
		body := data[b.start+b.header : b.end]
		switch b.kind {
		case "name":
			if len(body) > 4 {
				name = string(body[4:])
			}
		case "data":
			if len(body) > 8 {
				val = decodeMP4DataPayload(body)
			}
		}
	}
	if name != "" && val != "" {
		rep.addEntry("Container", name, val)
	}
}

func decodeMP4AtomValue(data []byte, inner span) string {
	// iTunes ilst atoms wrap their value in a "data" child box.
	if inner.len() >= 16 {
		if child, err := readMP4Box(data, inner.start, inner.end); err == nil && child.kind == "data" {
			return decodeMP4DataPayload(data[child.start+child.header : child.end])
		}
	}
	// QuickTime udta international text string: 2-byte length + 2-byte language + text.
	b := data[inner.start:inner.end]
	if len(b) >= 4 {
		strLen := int(binary.BigEndian.Uint16(b[0:2]))
		if strLen > 0 && 4+strLen <= len(b) {
			return decodeEXIFASCII(b[4 : 4+strLen])
		}
	}
	return decodeEXIFASCII(b)
}

func decodeMP4DataPayload(body []byte) string {
	if len(body) <= 8 {
		return ""
	}
	dataType := binary.BigEndian.Uint32(body[0:4]) & 0x00FFFFFF
	payload := body[8:]
	switch dataType {
	case 1: // UTF-8
		return string(payload)
	case 2: // UTF-16BE
		return decodeUTF16(payload, binary.BigEndian)
	case 13:
		return formatByteSummary("JPEG image", len(payload))
	case 14:
		return formatByteSummary("PNG image", len(payload))
	default:
		if utf8.Valid(payload) {
			return string(payload)
		}
		return ""
	}
}

// formatISO6709 turns "+37.7749-122.4194+015.0/" into readable coordinates.
func formatISO6709(s string) string {
	trimmed := strings.TrimSuffix(strings.TrimSpace(s), "/")
	if len(trimmed) < 4 || (trimmed[0] != '+' && trimmed[0] != '-') {
		return s
	}
	// Find the second sign (+/-) separating latitude and longitude.
	lonIdx := strings.IndexAny(trimmed[1:], "+-")
	if lonIdx < 0 {
		return s
	}
	lonIdx++
	latStr := trimmed[:lonIdx]
	rest := trimmed[lonIdx:]
	altIdx := strings.IndexAny(rest[1:], "+-")
	lonStr := rest
	var altStr string
	if altIdx >= 0 {
		lonStr = rest[:altIdx+1]
		altStr = rest[altIdx+1:]
	}
	lat, err1 := strconv.ParseFloat(latStr, 64)
	lon, err2 := strconv.ParseFloat(lonStr, 64)
	if err1 != nil || err2 != nil {
		return s
	}
	latRef, lonRef := "N", "E"
	if lat < 0 {
		latRef, lat = "S", -lat
	}
	if lon < 0 {
		lonRef, lon = "W", -lon
	}
	res := fmt.Sprintf("%.6f° %s, %.6f° %s", lat, latRef, lon, lonRef)
	if altStr != "" {
		if alt, err := strconv.ParseFloat(altStr, 64); err == nil {
			res += fmt.Sprintf(" (alt %.1f m)", alt)
		}
	}
	return res
}

// --- MP3 ID3v2 & ID3v1 decoders -----------------------------------------------

var id3FrameMeta = map[string]xmpPropMeta{
	"TIT2": {"Audio", "Title (TIT2)"},
	"TT2":  {"Audio", "Title (TT2)"},
	"TPE1": {"Author", "Artist (TPE1)"},
	"TP1":  {"Author", "Artist (TP1)"},
	"TPE2": {"Author", "Album Artist (TPE2)"},
	"TP2":  {"Author", "Album Artist (TP2)"},
	"TALB": {"Audio", "Album (TALB)"},
	"TAL":  {"Audio", "Album (TAL)"},
	"TCON": {"Audio", "Genre (TCON)"},
	"TCO":  {"Audio", "Genre (TCO)"},
	"TDRC": {"Dates", "Recording Date (TDRC)"},
	"TYER": {"Dates", "Year (TYER)"},
	"TYE":  {"Dates", "Year (TYE)"},
	"TENC": {"Software", "Encoded By (TENC)"},
	"TEN":  {"Software", "Encoded By (TEN)"},
	"TSSE": {"Software", "Encoder Settings (TSSE)"},
	"TSS":  {"Software", "Encoder Settings (TSS)"},
	"TCOM": {"Author", "Composer (TCOM)"},
	"TCM":  {"Author", "Composer (TCM)"},
	"TCOP": {"Author", "Copyright (TCOP)"},
	"TCR":  {"Author", "Copyright (TCR)"},
	"TPUB": {"Author", "Publisher (TPUB)"},
	"TPB":  {"Author", "Publisher (TPB)"},
}

func extractID3v2(tag []byte, rep *Report) {
	if len(tag) < 10 || string(tag[:3]) != "ID3" {
		return
	}
	ver := tag[3]
	flags := tag[5]
	pos := 10
	end := len(tag)
	if flags&0x10 != 0 && end >= 20 {
		end -= 10 // footer
	}
	// Extended header.
	if flags&0x40 != 0 && pos+4 <= end {
		var extSize int
		if ver == 4 {
			extSize = int(tag[pos])<<21 | int(tag[pos+1])<<14 | int(tag[pos+2])<<7 | int(tag[pos+3])
			pos += extSize
		} else {
			extSize = int(binary.BigEndian.Uint32(tag[pos : pos+4]))
			pos += 4 + extSize
		}
		if pos > end {
			return
		}
	}

	const maxFrames = 512
	for frames := 0; frames < maxFrames && pos < end; frames++ {
		if tag[pos] == 0 {
			break // padding
		}
		var id string
		var size int
		if ver == 2 {
			if pos+6 > end {
				break
			}
			id = string(tag[pos : pos+3])
			size = int(tag[pos+3])<<16 | int(tag[pos+4])<<8 | int(tag[pos+5])
			pos += 6
		} else {
			if pos+10 > end {
				break
			}
			id = string(tag[pos : pos+4])
			if ver == 4 {
				size = int(tag[pos+4])<<21 | int(tag[pos+5])<<14 | int(tag[pos+6])<<7 | int(tag[pos+7])
			} else {
				size = int(binary.BigEndian.Uint32(tag[pos+4 : pos+8]))
			}
			pos += 10
		}
		if size <= 0 || size > end-pos || !isPrintableASCII([]byte(id)) {
			break
		}
		payload := tag[pos : pos+size]
		pos += size

		switch id {
		case "APIC", "PIC":
			mime := "image"
			if id == "APIC" && len(payload) > 2 {
				if z := bytes.IndexByte(payload[1:], 0); z > 0 && z < 64 {
					mime = string(payload[1 : 1+z])
				}
			} else if id == "PIC" && len(payload) > 4 {
				mime = string(payload[1:4])
			}
			rep.addEntry("Audio", "Cover Art ("+id+")", fmt.Sprintf("APIC cover art (%s, %s)", mime, formatCompactBytes(len(payload))))
		case "COMM", "COM":
			if len(payload) > 4 {
				enc := payload[0]
				rest := payload[4:]
				_, text := splitID3EncodedPair(enc, rest)
				if text != "" {
					rep.addEntry("Comment", "Comment ("+id+")", text)
				}
			}
		case "TXXX", "TXX":
			if len(payload) > 1 {
				desc, val := splitID3EncodedPair(payload[0], payload[1:])
				if val != "" {
					tagLabel := "User Text (TXXX)"
					if desc != "" {
						tagLabel = desc
					}
					rep.addEntry("Audio", tagLabel, val)
				}
			}
		default:
			if meta, ok := id3FrameMeta[id]; ok && len(payload) > 1 {
				val := decodeID3Text(payload[0], payload[1:])
				rep.addEntry(meta.category, meta.tag, val)
			}
		}
	}
}

func decodeID3Text(enc byte, b []byte) string {
	switch enc {
	case 0: // ISO-8859-1
		return decodeLatin1(b)
	case 1: // UTF-16 with BOM
		if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
			return decodeUTF16(b[2:], binary.LittleEndian)
		}
		if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
			return decodeUTF16(b[2:], binary.BigEndian)
		}
		return decodeUTF16(b, binary.BigEndian)
	case 2: // UTF-16BE
		return decodeUTF16(b, binary.BigEndian)
	case 3: // UTF-8
		return decodeEXIFASCII(b)
	default:
		return decodeEXIFASCII(b)
	}
}

func splitID3EncodedPair(enc byte, b []byte) (first, second string) {
	if enc == 1 || enc == 2 {
		// Double-null terminator aligned to 2 bytes.
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				return decodeID3Text(enc, b[:i]), decodeID3Text(enc, b[i+2:])
			}
		}
		return "", decodeID3Text(enc, b)
	}
	if before, after, ok := bytes.Cut(b, []byte{0}); ok {
		return decodeID3Text(enc, before), decodeID3Text(enc, after)
	}
	return "", decodeID3Text(enc, b)
}

func extractID3v1(tag []byte, rep *Report) {
	if len(tag) != 128 || string(tag[:3]) != "TAG" {
		return
	}
	read := func(b []byte) string { return strings.TrimRight(decodeLatin1(b), " \x00") }
	if v := read(tag[3:33]); v != "" {
		rep.addEntry("Audio", "ID3v1 Title", v)
	}
	if v := read(tag[33:63]); v != "" {
		rep.addEntry("Author", "ID3v1 Artist", v)
	}
	if v := read(tag[63:93]); v != "" {
		rep.addEntry("Audio", "ID3v1 Album", v)
	}
	if v := read(tag[93:97]); v != "" {
		rep.addEntry("Dates", "ID3v1 Year", v)
	}
	comment := tag[97:127]
	if comment[28] == 0 && comment[29] != 0 {
		comment = comment[:28] // ID3v1.1 track number
	}
	if v := read(comment); v != "" {
		rep.addEntry("Comment", "ID3v1 Comment", v)
	}
}

// --- WAV chunk decoders -------------------------------------------------------

var wavInfoMeta = map[string]xmpPropMeta{
	"INAM": {"Audio", "Title (INAM)"},
	"IART": {"Author", "Artist (IART)"},
	"ISFT": {"Software", "Software (ISFT)"},
	"ICRD": {"Dates", "Creation Date (ICRD)"},
	"ICMT": {"Comment", "Comment (ICMT)"},
	"ICOP": {"Author", "Copyright (ICOP)"},
	"IENG": {"Author", "Engineer (IENG)"},
	"IPRD": {"Audio", "Album/Product (IPRD)"},
	"IGNR": {"Audio", "Genre (IGNR)"},
	"ITCH": {"Author", "Technician (ITCH)"},
	"ISRC": {"Author", "Source (ISRC)"},
}

func extractWAVChunkMeta(id string, payload []byte, rep *Report) {
	switch {
	case id == "LIST" && len(payload) >= 4 && string(payload[:4]) == "INFO":
		for pos := 4; pos+8 <= len(payload); {
			subID := string(payload[pos : pos+4])
			size := int(binary.LittleEndian.Uint32(payload[pos+4 : pos+8]))
			pos += 8
			if size < 0 || size > len(payload)-pos {
				break
			}
			val := decodeEXIFASCII(payload[pos : pos+size])
			if meta, ok := wavInfoMeta[subID]; ok {
				rep.addEntry(meta.category, meta.tag, val)
			} else if isPrintableASCII([]byte(subID)) {
				rep.addEntry("Audio", "INFO/"+subID, val)
			}
			pos += size + size&1
		}
	case id == "bext" && len(payload) >= 338:
		if v := decodeEXIFASCII(payload[0:256]); v != "" {
			rep.addEntry("Comment", "bext Description", v)
		}
		if v := decodeEXIFASCII(payload[256:288]); v != "" {
			rep.addEntry("Author", "bext Originator", v)
		}
		if v := decodeEXIFASCII(payload[288:320]); v != "" {
			rep.addEntry("Container", "bext OriginatorReference", v)
		}
		date := decodeEXIFASCII(payload[320:330])
		tm := decodeEXIFASCII(payload[330:338])
		if date != "" || tm != "" {
			rep.addEntry("Dates", "bext OriginationDate", strings.TrimSpace(date+" "+tm))
		}
	case strings.EqualFold(id, "id3 "):
		extractID3v2(payload, rep)
	case id == "_PMX" || id == "iXML":
		extractXMP(payload, rep)
	}
}

// --- PDF string & date decoders -----------------------------------------------

// pdfDocEncodingHigh maps bytes 0x80..0x9F in PDFDocEncoding to Unicode runes.
var pdfDocEncodingHigh = [32]rune{
	0x2022, 0x2020, 0x2021, 0x2026, 0x2014, 0x2013, 0x0192, 0x2044,
	0x2039, 0x203A, 0x2212, 0x2030, 0x201E, 0x201C, 0x201D, 0x2018,
	0x2019, 0x201A, 0x2122, 0xFB01, 0xFB02, 0x0141, 0x0152, 0x0160,
	0x0178, 0x017D, 0x0131, 0x0142, 0x0153, 0x0161, 0x017E, 0xFFFD,
}

func decodePDFStringToken(raw []byte) string {
	if len(raw) < 2 {
		return ""
	}
	var decoded []byte
	switch raw[0] {
	case '(':
		decoded = unescapePDFLiteral(raw[1 : len(raw)-1])
	case '<':
		decoded = decodePDFHex(raw[1 : len(raw)-1])
	default:
		return ""
	}
	switch {
	case len(decoded) >= 2 && decoded[0] == 0xFE && decoded[1] == 0xFF:
		return decodeUTF16(decoded[2:], binary.BigEndian)
	case len(decoded) >= 3 && decoded[0] == 0xEF && decoded[1] == 0xBB && decoded[2] == 0xBF:
		return string(decoded[3:])
	default:
		var out strings.Builder
		out.Grow(len(decoded))
		for _, c := range decoded {
			switch {
			case c >= 0x80 && c <= 0x9F:
				out.WriteRune(pdfDocEncodingHigh[c-0x80])
			case c == 0xA0:
				out.WriteRune(0x20AC) // Euro sign in PDFDocEncoding
			default:
				out.WriteRune(rune(c))
			}
		}
		return out.String()
	}
}

func unescapePDFLiteral(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' || i+1 >= len(b) {
			out = append(out, b[i])
			continue
		}
		i++
		switch c := b[i]; {
		case c == 'n':
			out = append(out, '\n')
		case c == 'r':
			out = append(out, '\r')
		case c == 't':
			out = append(out, '\t')
		case c == 'b':
			out = append(out, '\b')
		case c == 'f':
			out = append(out, '\f')
		case c == '\r':
			if i+1 < len(b) && b[i+1] == '\n' {
				i++
			}
		case c == '\n':
			// line continuation
		case c >= '0' && c <= '7':
			v := int(c - '0')
			for range 2 {
				if i+1 < len(b) && b[i+1] >= '0' && b[i+1] <= '7' {
					i++
					v = v*8 + int(b[i]-'0')
				} else {
					break
				}
			}
			out = append(out, byte(v))
		default:
			out = append(out, c)
		}
	}
	return out
}

func decodePDFHex(b []byte) []byte {
	out := make([]byte, 0, len(b)/2+1)
	var hi byte
	hasHi := false
	for _, c := range b {
		v, ok := unhexByte(c)
		if !ok {
			continue
		}
		if !hasHi {
			hi, hasHi = v, true
		} else {
			out = append(out, hi<<4|v)
			hasHi = false
		}
	}
	if hasHi {
		out = append(out, hi<<4)
	}
	return out
}

// formatPDFDate converts "D:20250512143000+02'00'" into "2025-05-12 14:30:00 +02:00".
func formatPDFDate(s string) string {
	trimmed := strings.TrimSpace(s)
	rest, ok := strings.CutPrefix(trimmed, "D:")
	if !ok || len(rest) < 8 {
		return s
	}
	for _, c := range rest[:8] {
		if c < '0' || c > '9' {
			return s
		}
	}
	out := rest[0:4] + "-" + rest[4:6] + "-" + rest[6:8]
	if len(rest) >= 14 {
		out += " " + rest[8:10] + ":" + rest[10:12] + ":" + rest[12:14]
		tz := strings.TrimSpace(rest[14:])
		switch {
		case tz == "Z" || tz == "Z00'00'" || tz == "+00'00'" || tz == "-00'00'":
			out += " UTC"
		case len(tz) >= 3 && (tz[0] == '+' || tz[0] == '-'):
			tz = strings.TrimSuffix(strings.ReplaceAll(tz, "'", ":"), ":")
			out += " " + tz
		}
	}
	return out
}

func pdfInfoCategory(key string) string {
	switch key {
	case "Author":
		return "Author"
	case "Creator", "Producer":
		return "Software"
	case "CreationDate", "ModDate":
		return "Dates"
	case "Title", "Subject", "Keywords":
		return "Document"
	default:
		return "Document"
	}
}
