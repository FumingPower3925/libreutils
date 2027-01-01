package sheetconv

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

// repeatCount reads a table:number-*-repeated attribute. A count beyond the
// limit is refused, whatever it would have repeated: that is how a few bytes
// become billions of cells.
func repeatCount(tok ooxml.Token, attr string, limit int) (int, error) {
	raw := tok.Attr(attr)
	if raw == "" {
		return 1, nil
	}
	digits := strings.TrimLeft(raw, "0")
	if raw == "" || strings.Trim(raw, "0123456789") != "" || digits == "" {
		return 0, fmt.Errorf("%s=%q is not a repeat count", attr, raw)
	}
	if len(digits) > 9 || atoi(digits) > limit {
		return 0, fmt.Errorf("the repeat count %s of %s is beyond the limit of %d", digits, attr, limit)
	}
	return atoi(digits), nil
}

// odsTimeValue turns PT10H30M00S into 10:30:00.
func odsTimeValue(s string) (string, bool) {
	m := odsTime.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d:%02d", atoi(m[1]), atoi(m[2]), atoi(m[3])), true
}

// odsDateValue keeps a date as ISO 8601 without fractions or zone.
func odsDateValue(s string) (string, bool) {
	m := odsDate.FindStringSubmatch(s)
	if len(m) < 7 || len(m[1]) != 4 || !validDate(atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), atoi(m[5]), atoi(m[6])) {
		return "", false
	}
	out := m[1] + "-" + m[2] + "-" + m[3]
	if m[4] != "" {
		out += "T" + m[4] + ":" + m[5] + ":" + m[6]
	}
	return out, true
}

func readODS(pkg *ooxml.Package) (*Workbook, error) {
	if data, ok, err := pkg.Read("mimetype"); err != nil {
		return nil, err
	} else if ok && !strings.HasPrefix(strings.TrimSpace(string(data)), "application/vnd.oasis.opendocument.spreadsheet") {
		return nil, ErrNotODSSheet
	}
	sc, ok, err := xmlPart(pkg, "content.xml")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotBook
	}

	wb := &Workbook{}
	cnt := &counter{}
	var (
		g          grid
		tableDepth int
		sheetName  string
		sawSheet   bool
		rowPos     int
		inRow      bool
		row        []Cell
		rowRepeat  int
		colPos     int
		// A cell being read.
		inCell, inP, skip    int
		cell                 Cell
		cellRepeat           int
		cellText             strings.Builder
		paragraphs           int
		valueType, valueAttr string
	)
	g.n = cnt

	endCell := func() error {
		c := cell
		text := cellText.String()
		switch valueType {
		case "float", "percentage", "currency":
			if isNumeral(valueAttr) {
				c = Cell{Number, valueAttr}
			} else if text != "" {
				c = Cell{Text, text}
			}
		case "boolean":
			switch valueAttr {
			case "true", "false":
				c = Cell{Bool, valueAttr}
			}
		case "date":
			if iso, ok := odsDateValue(valueAttr); ok {
				c = Cell{Date, iso}
			} else if valueAttr != "" {
				c = Cell{Text, valueAttr}
			}
		case "time":
			if t, ok := odsTimeValue(valueAttr); ok {
				c = Cell{Date, t}
			} else if valueAttr != "" {
				c = Cell{Text, valueAttr}
			}
		default:
			// "string" and cells with no type at all.
			if valueType == "string" && valueAttr != "" && text == "" {
				text = valueAttr
			}
			if text != "" {
				c = Cell{Text, text}
			}
		}
		if c.Kind == Empty {
			colPos += cellRepeat
			return nil
		}
		if colPos+cellRepeat > MaxCols {
			return fmt.Errorf("a row has more than %d columns, the limit of a sheet", MaxCols)
		}
		if cnt.cells+cellRepeat > MaxCells {
			return tooMany("cells", MaxCells)
		}
		if err := cnt.charge(c, cellRepeat); err != nil {
			return err
		}
		for range cellRepeat {
			row = append(row, make([]Cell, colPos+1-len(row))...)
			row[colPos] = c
			colPos++
		}
		cnt.cells += cellRepeat
		return nil
	}

	endRow := func() error {
		nonEmpty := false
		for _, c := range row {
			if c.Kind != Empty {
				nonEmpty = true
				break
			}
		}
		if !nonEmpty {
			rowPos += rowRepeat
			if rowPos > MaxRows {
				return fmt.Errorf("a sheet has more than %d rows", MaxRows)
			}
			return nil
		}
		if rowPos+rowRepeat > MaxRows {
			return fmt.Errorf("a sheet has more than %d rows", MaxRows)
		}
		if rowRepeat > 1 {
			if cnt.cells+(rowRepeat-1)*len(row) > MaxCells {
				return tooMany("cells", MaxCells)
			}
			for _, c := range row {
				if c.Kind != Empty {
					cnt.cells += rowRepeat - 1
					if err := cnt.charge(c, rowRepeat-1); err != nil {
						return err
					}
				}
			}
		}
		for len(g.rows) < rowPos {
			g.rows = append(g.rows, nil)
		}
		for range rowRepeat {
			g.rows = append(g.rows, row)
		}
		rowPos += rowRepeat
		return nil
	}

	for {
		tok, more, err := sc.Next()
		if err != nil {
			return nil, badPart("content.xml", err)
		}
		if !more {
			break
		}
		if tok.Kind == ooxml.Start && tok.Name == "spreadsheet" {
			sawSheet = true
		}
		switch tok.Kind {
		case ooxml.Start:
			switch tok.Name {
			case "table":
				if tableDepth == 0 {
					if len(wb.Sheets) >= MaxSheets {
						return nil, tooMany("sheets", MaxSheets)
					}
					sheetName = tok.Attr("name")
					g = grid{n: cnt}
					rowPos = 0
				}
				tableDepth++
			case "table-row":
				if tableDepth != 1 {
					break
				}
				inRow = true
				row, colPos = nil, 0
				if rowRepeat, err = repeatCount(tok, "number-rows-repeated", MaxRepeat); err != nil {
					return nil, err
				}
			case "table-cell", "covered-table-cell":
				if !inRow || inCell > 0 || tableDepth != 1 {
					if inCell > 0 {
						inCell++
					}
					break
				}
				inCell = 1
				cell, paragraphs = Cell{}, 0
				cellText.Reset()
				valueType = tok.Attr("value-type")
				valueAttr = ""
				switch valueType {
				case "float", "percentage", "currency":
					valueAttr = tok.Attr("value")
				case "boolean":
					valueAttr = tok.Attr("boolean-value")
				case "date":
					valueAttr = tok.Attr("date-value")
				case "time":
					valueAttr = tok.Attr("time-value")
				case "string":
					valueAttr = tok.Attr("string-value")
				}
				if tok.Name == "covered-table-cell" {
					valueType, valueAttr = "", ""
				}
				if cellRepeat, err = repeatCount(tok, "number-columns-repeated", MaxCols); err != nil {
					return nil, err
				}
			case "annotation":
				if inCell > 0 {
					skip++
				}
			case "p":
				if inCell > 0 && skip == 0 {
					inP++
					if inP == 1 {
						if paragraphs > 0 {
							cellText.WriteByte('\n')
						}
						paragraphs++
					}
				}
			case "s":
				if inP > 0 && skip == 0 {
					n := 1
					if c, err := strconv.Atoi(tok.Attr("c")); err == nil && c > 0 {
						n = min(c, 1000)
					}
					cellText.WriteString(strings.Repeat(" ", n))
				}
			case "tab":
				if inP > 0 && skip == 0 {
					cellText.WriteByte('\t')
				}
			case "line-break":
				if inP > 0 && skip == 0 {
					cellText.WriteByte('\n')
				}
			}
		case ooxml.End:
			switch tok.Name {
			case "table":
				tableDepth--
				if tableDepth == 0 {
					rows, err := g.finish()
					if err != nil {
						return nil, err
					}
					wb.Sheets = append(wb.Sheets, Sheet{Name: sheetName, Rows: rows})
				}
			case "table-row":
				if inRow && tableDepth == 1 {
					if err := endRow(); err != nil {
						return nil, err
					}
					inRow = false
				}
			case "table-cell", "covered-table-cell":
				if inCell > 1 {
					inCell--
				} else if inCell == 1 {
					inCell = 0
					if err := endCell(); err != nil {
						return nil, err
					}
				}
			case "annotation":
				if skip > 0 {
					skip--
				}
			case "p":
				if inP > 0 && skip == 0 {
					inP--
				}
			}
		case ooxml.Text:
			if inP > 0 && skip == 0 {
				cellText.WriteString(tok.Text)
			}
		}
	}
	if !sawSheet {
		return nil, ErrNotODSSheet
	}
	if len(wb.Sheets) == 0 {
		return nil, errors.New("the spreadsheet has no sheets")
	}
	wb.normalizeNames()
	if wb.Empty() {
		return nil, ErrEmpty
	}
	return wb, nil
}
