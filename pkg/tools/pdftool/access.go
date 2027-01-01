package pdftool

import "fmt"

// Get returns the value under a key of a dictionary or a stream, and whether
// it is there. The value is not resolved: a reference stays a reference.
func (v Value) Get(key string) (Value, bool) { return v.dictGet(key) }

// Trailer is the trailer dictionary of the document.
func (d *Document) Trailer() Value { return d.trailer }

// Inherited returns an attribute of a page that may come from its ancestors:
// Resources, MediaBox, CropBox or Rotate.
func (p PageInfo) Inherited(key string) (Value, bool) {
	v, ok := p.inherited[key]
	return v, ok
}

// ResolveDeep is Resolve, but for a dictionary or an array it also resolves the
// values inside it, one level down, so that a reader can look at them without
// chasing references itself. Streams keep their bytes.
func (d *Document) ResolveDeep(v Value) (Value, error) {
	cur, err := d.Resolve(v)
	if err != nil {
		return Value{}, err
	}
	switch cur.Kind {
	case KindDict, KindStream:
		out := cur
		out.Dict = make([]DictEntry, len(cur.Dict))
		for i, e := range cur.Dict {
			out.Dict[i] = e
			if e.Val.Kind == KindRef {
				r, err := d.Resolve(e.Val)
				if err != nil {
					return Value{}, err
				}
				out.Dict[i].Val = r
			}
		}
		return out, nil
	case KindArray:
		out := cur
		out.Array = make([]Value, len(cur.Array))
		for i, e := range cur.Array {
			out.Array[i] = e
			if e.Kind == KindRef {
				r, err := d.Resolve(e)
				if err != nil {
					return Value{}, err
				}
				out.Array[i] = r
			}
		}
		return out, nil
	}
	return cur, nil
}

// DecodeStream returns the bytes of a stream with its filters undone. Only
// Flate is supported, as in the rest of the package, and the output is bounded
// by MaxInflateBytes.
func (d *Document) DecodeStream(stm Value) ([]byte, error) {
	if stm.Kind != KindStream {
		return nil, fmt.Errorf("%w: not a stream", ErrCorrupt)
	}
	cp := stm
	cp.Dict = append([]DictEntry(nil), stm.Dict...)
	for i, e := range cp.Dict {
		if e.Key != "Filter" && e.Key != "DecodeParms" {
			continue
		}
		r, err := d.Resolve(e.Val)
		if err != nil {
			return nil, err
		}
		if r.Kind == KindArray && e.Key == "DecodeParms" {
			// One set of parameters for each filter: the first is the one
			// that matters for a single Flate.
			if len(r.Array) > 0 {
				if first, err := d.Resolve(r.Array[0]); err == nil {
					r = first
				}
			}
		}
		if r.Kind == KindDict && e.Key == "DecodeParms" {
			r, err = d.ResolveDeep(r)
			if err != nil {
				return nil, err
			}
		}
		cp.Dict[i].Val = r
	}
	return decodeStreamBytes(cp)
}

// PageContents returns the content of a page: its content streams, decoded
// and joined with a newline between them.
func (d *Document) PageContents(page int) ([]byte, error) {
	if page < 1 || page > len(d.Pages) {
		return nil, fmt.Errorf("page %d is out of range", page)
	}
	node, err := d.GetObject(d.Pages[page-1].ObjNum)
	if err != nil {
		return nil, err
	}
	node, err = d.Resolve(node)
	if err != nil || node.Kind != KindDict {
		return nil, fmt.Errorf("%w: invalid page object", ErrCorrupt)
	}
	cv, ok := node.Get("Contents")
	if !ok {
		return nil, nil
	}
	cv, err = d.Resolve(cv)
	if err != nil {
		return nil, err
	}
	var streams []Value
	switch cv.Kind {
	case KindStream:
		streams = []Value{cv}
	case KindArray:
		for _, e := range cv.Array {
			s, err := d.Resolve(e)
			if err != nil {
				return nil, err
			}
			if s.Kind == KindStream {
				streams = append(streams, s)
			}
		}
	}
	var out []byte
	for _, s := range streams {
		b, err := d.DecodeStream(s)
		if err != nil {
			return nil, err
		}
		if len(out)+len(b) > 4*MaxInflateBytes {
			return nil, fmt.Errorf("%w: the content of page %d is too large", ErrCorrupt, page)
		}
		out = append(out, b...)
		out = append(out, '\n')
	}
	return out, nil
}

// PageResources returns the resources of a page, resolved.
func (d *Document) PageResources(page int) (Value, error) {
	if page < 1 || page > len(d.Pages) {
		return Value{}, fmt.Errorf("page %d is out of range", page)
	}
	rv, ok := d.Pages[page-1].inherited["Resources"]
	if !ok {
		return Value{Kind: KindNull}, nil
	}
	return d.Resolve(rv)
}
