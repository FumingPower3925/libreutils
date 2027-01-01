// Package ooxml is what the office converters share: a ZIP reader that
// refuses zip bombs, a ZIP writer whose output is the same every time, and an
// XML scanner that never expands entities or loads anything.
//
// The browser twin of this package is written into the scripts of the
// converters, and the tests hold the two to the same answers and the same
// messages.
package ooxml

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"strings"
)

// Limits bound what a package may unpack to. Every limit is checked against
// the sizes a package declares before anything is inflated, and the inflated
// bytes are held to the declared size, so that a package cannot lie its way
// past them.
type Limits struct {
	// MaxArchive is the largest package, in bytes.
	MaxArchive int64
	// MaxEntries is the most entries a package may list.
	MaxEntries int
	// MaxEntry is the most bytes one entry may unpack to.
	MaxEntry int64
	// MaxTotal is the most bytes the entries read may unpack to together.
	MaxTotal int64
	// MaxRatio is how many times its compressed size an entry of more than
	// 1 MiB may unpack to.
	MaxRatio int64
}

// bombFloor is the size below which the ratio of an entry does not matter.
const bombFloor = 1 << 20

// Messages shared with the browser script.
var (
	ErrNotZip    = errors.New("this is not a ZIP-based document: the file is damaged or in another format")
	ErrLegacy    = errors.New("this file is in a legacy binary format or is password-protected, so it cannot be read")
	ErrEncrypted = errors.New("this document is password-protected: an entry of the package is encrypted")
	ErrZip64     = errors.New("ZIP64 packages are not supported")
)

// Mib names a size in mebibytes for a message.
func Mib(n int64) string { return fmt.Sprintf("%d MiB", n>>20) }

type entry struct {
	name          string
	flags, method uint16
	crc           uint32
	csize, usize  uint32
	offset        uint32
}

// Package is a ZIP file read through its central directory.
type Package struct {
	data    []byte
	lim     Limits
	entries map[string]*entry
	names   []string
	total   int64
}

// Open reads the list of entries of a ZIP file. Nothing is inflated yet.
func Open(data []byte, lim Limits) (*Package, error) {
	if int64(len(data)) > lim.MaxArchive {
		return nil, fmt.Errorf("the file is %s; the limit is %s", Mib(int64(len(data))), Mib(lim.MaxArchive))
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		return nil, ErrLegacy
	}
	// The end of central directory record is in the last 64 KiB.
	end := -1
	lo := max(len(data)-(22+65535), 0)
	for i := len(data) - 22; i >= lo; i-- {
		if binary.LittleEndian.Uint32(data[i:]) == 0x06054b50 && i+22+int(binary.LittleEndian.Uint16(data[i+20:])) <= len(data) {
			end = i
			break
		}
	}
	if end < 0 {
		return nil, ErrNotZip
	}
	count := int(binary.LittleEndian.Uint16(data[end+10:]))
	size := binary.LittleEndian.Uint32(data[end+12:])
	offset := binary.LittleEndian.Uint32(data[end+16:])
	if count == 0xFFFF || size == 0xFFFFFFFF || offset == 0xFFFFFFFF {
		return nil, ErrZip64
	}
	if count > lim.MaxEntries {
		return nil, fmt.Errorf("the package lists %d entries; the limit is %d", count, lim.MaxEntries)
	}
	if int64(offset)+int64(size) > int64(end) {
		return nil, ErrNotZip
	}
	p := &Package{data: data, lim: lim, entries: make(map[string]*entry, count)}
	pos := int(offset)
	for range count {
		if pos+46 > len(data) || binary.LittleEndian.Uint32(data[pos:]) != 0x02014b50 {
			return nil, ErrNotZip
		}
		n, m, k := int(binary.LittleEndian.Uint16(data[pos+28:])), int(binary.LittleEndian.Uint16(data[pos+30:])), int(binary.LittleEndian.Uint16(data[pos+32:]))
		if pos+46+n+m+k > len(data) {
			return nil, ErrNotZip
		}
		e := &entry{
			name:   strings.ReplaceAll(strings.ToValidUTF8(string(data[pos+46:pos+46+n]), "\uFFFD"), "\\", "/"),
			flags:  binary.LittleEndian.Uint16(data[pos+8:]),
			method: binary.LittleEndian.Uint16(data[pos+10:]),
			crc:    binary.LittleEndian.Uint32(data[pos+16:]),
			csize:  binary.LittleEndian.Uint32(data[pos+20:]),
			usize:  binary.LittleEndian.Uint32(data[pos+24:]),
			offset: binary.LittleEndian.Uint32(data[pos+42:]),
		}
		if e.csize == 0xFFFFFFFF || e.usize == 0xFFFFFFFF || e.offset == 0xFFFFFFFF {
			return nil, ErrZip64
		}
		if _, dup := p.entries[e.name]; !dup {
			p.entries[e.name] = e
			p.names = append(p.names, e.name)
		}
		pos += 46 + n + m + k
	}
	return p, nil
}

// Names lists the entries in the order of the central directory.
func (p *Package) Names() []string { return p.names }

// Has reports whether the package has an entry of that name.
func (p *Package) Has(name string) bool { _, ok := p.entries[name]; return ok }

// Read unpacks one entry, or returns nil and false when it is not there. The
// error is a problem with the entry.
func (p *Package) Read(name string) ([]byte, bool, error) {
	e, ok := p.entries[name]
	if !ok {
		return nil, false, nil
	}
	if e.flags&1 != 0 {
		return nil, true, ErrEncrypted
	}
	if e.method != 0 && e.method != 8 {
		return nil, true, fmt.Errorf("the package entry %q uses compression method %d, which is not supported", name, e.method)
	}
	usize, csize := int64(e.usize), int64(e.csize)
	if usize > p.lim.MaxEntry {
		return nil, true, fmt.Errorf("the package entry %q unpacks to more than %s; refusing to read it", name, Mib(p.lim.MaxEntry))
	}
	if usize > bombFloor && usize > max(csize, 1)*p.lim.MaxRatio {
		return nil, true, fmt.Errorf("the package entry %q unpacks to more than %d times its size; refusing to read it (possible zip bomb)", name, p.lim.MaxRatio)
	}
	if p.total+usize > p.lim.MaxTotal {
		return nil, true, fmt.Errorf("the package unpacks to more than %s; refusing to read it (possible zip bomb)", Mib(p.lim.MaxTotal))
	}
	damaged := fmt.Errorf("the package entry %q is damaged", name)
	at := int(e.offset)
	if at+30 > len(p.data) || binary.LittleEndian.Uint32(p.data[at:]) != 0x04034b50 {
		return nil, true, damaged
	}
	start := at + 30 + int(binary.LittleEndian.Uint16(p.data[at+26:])) + int(binary.LittleEndian.Uint16(p.data[at+28:]))
	if start+int(csize) > len(p.data) {
		return nil, true, damaged
	}
	raw := p.data[start : start+int(csize)]
	var out []byte
	if e.method == 0 {
		if usize != csize {
			return nil, true, damaged
		}
		out = raw
	} else {
		r := flate.NewReader(bytes.NewReader(raw))
		var err error
		out, err = io.ReadAll(io.LimitReader(r, usize+1))
		_ = r.Close()
		if err != nil || int64(len(out)) != usize {
			return nil, true, damaged
		}
	}
	if crc32.ChecksumIEEE(out) != e.crc {
		return nil, true, damaged
	}
	p.total += usize
	return out, true, nil
}

// File is one entry to write.
type File struct {
	Name string
	Data []byte
	// Store writes the entry without compression, as the OpenDocument
	// mimetype entry must be.
	Store bool
}

// Write makes a ZIP file. The entries keep their order, the time stamps are
// fixed and nothing else varies, so the same files always give the same
// bytes. With store, nothing is compressed at all.
func Write(files []File, store bool) ([]byte, error) {
	var out, central bytes.Buffer
	le := binary.LittleEndian
	// One compressor and one buffer serve every entry: a flate writer holds
	// several hundred KiB, and a package may have thousands of entries. Reset
	// gives the same output as a new writer, so the bytes do not change.
	var (
		z  bytes.Buffer
		fw *flate.Writer
	)
	for _, f := range files {
		data := f.Data
		method := uint16(0)
		if !store && !f.Store && len(data) > 0 {
			z.Reset()
			if fw == nil {
				var err error
				if fw, err = flate.NewWriter(&z, flate.BestCompression); err != nil {
					return nil, err
				}
			} else {
				fw.Reset(&z)
			}
			if _, err := fw.Write(data); err != nil {
				return nil, err
			}
			if err := fw.Close(); err != nil {
				return nil, err
			}
			if z.Len() < len(data) {
				data, method = z.Bytes(), 8
			}
		}
		offset := out.Len()
		crc := crc32.ChecksumIEEE(f.Data)
		header := make([]byte, 0, 46)
		// 1980-01-01 00:00:00.
		header = le.AppendUint16(header, 20)
		header = le.AppendUint16(header, 0)
		header = le.AppendUint16(header, method)
		header = le.AppendUint16(header, 0)
		header = le.AppendUint16(header, 0x21)
		header = le.AppendUint32(header, crc)
		header = le.AppendUint32(header, uint32(len(data)))
		header = le.AppendUint32(header, uint32(len(f.Data)))
		header = le.AppendUint16(header, uint16(len(f.Name)))
		header = le.AppendUint16(header, 0)
		out.Write(le.AppendUint32(nil, 0x04034b50))
		out.Write(header)
		out.WriteString(f.Name)
		out.Write(data)

		central.Write(le.AppendUint32(nil, 0x02014b50))
		central.Write(le.AppendUint16(nil, 20))
		central.Write(header)
		central.Write(make([]byte, 6)) // comment length, disk number, internal attributes
		central.Write(le.AppendUint32(nil, 0))
		central.Write(le.AppendUint32(nil, uint32(offset)))
		central.WriteString(f.Name)
	}
	if len(files) > 0xFFFE || out.Len() > 1<<31 {
		return nil, errors.New("the package is too large to write")
	}
	dir := out.Len()
	out.Write(central.Bytes())
	out.Write(le.AppendUint32(nil, 0x06054b50))
	out.Write(make([]byte, 4))
	out.Write(le.AppendUint16(nil, uint16(len(files))))
	out.Write(le.AppendUint16(nil, uint16(len(files))))
	out.Write(le.AppendUint32(nil, uint32(central.Len())))
	out.Write(le.AppendUint32(nil, uint32(dir)))
	out.Write(make([]byte, 2))
	return out.Bytes(), nil
}
