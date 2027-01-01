package pdftool

import "bytes"

// DictGet looks up key in a dictionary or stream value.
func (v Value) DictGet(key string) (Value, bool) {
	return v.dictGet(key)
}

// Inherited returns an inherited page attribute (MediaBox, CropBox, Resources,
// Rotate) collected while walking the page tree.
func (p PageInfo) Inherited(key string) (Value, bool) {
	if p.inherited == nil {
		return Value{}, false
	}
	v, ok := p.inherited[key]
	return v, ok
}

// Trailer returns the parsed trailer dictionary of d.
func (d *Document) Trailer() Value {
	return d.trailer
}

// ObjectCount returns the number of in-use entries in the document's xref table.
func (d *Document) ObjectCount() int {
	count := 0
	for _, e := range d.xref {
		if e.inUse {
			count++
		}
	}
	return count
}

// DecodeStream decompresses a PDF stream (FlateDecode and PNG predictors)
// subject to MaxInflateBytes.
func DecodeStream(stm Value) ([]byte, error) {
	return decodeStreamBytes(stm)
}

// WriteValue serializes a PDF Value into buf using canonical PDF syntax.
func WriteValue(buf *bytes.Buffer, v Value) {
	writeValue(buf, v)
}
