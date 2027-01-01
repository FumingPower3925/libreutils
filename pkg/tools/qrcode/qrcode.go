// Package qrcode implements a pure-Go ISO/IEC 18004 QR code encoder (versions
// 1 to 40, error correction levels L/M/Q/H, Byte mode UTF-8, optimal mask
// selection, Reed-Solomon GF(256) ECC), payload formatters (Wi-Fi, vCard,
// Email), SVG rendering, and a built-in QR matrix and RGBA image decoder.
package qrcode

import (
	"errors"
	"fmt"
	"strings"
)

// Level is the QR error correction level.
type Level string

const (
	LevelL Level = "L" // ~7% recovery
	LevelM Level = "M" // ~15% recovery
	LevelQ Level = "Q" // ~25% recovery
	LevelH Level = "H" // ~30% recovery
)

func levelIndex(l Level) (int, error) {
	switch l {
	case LevelL:
		return 0, nil
	case LevelM:
		return 1, nil
	case LevelQ:
		return 2, nil
	case LevelH:
		return 3, nil
	default:
		return -1, fmt.Errorf("unknown error correction level %q", l)
	}
}

// formatBits maps level index [L,M,Q,H] to the 2-bit ISO format indicator.
var formatBits = [4]int{1, 0, 3, 2}

// ISO/IEC 18004 Table 9: EC codewords per block for [levelIndex][version] (version 1..40).
var ecCodewordsPerBlock = [4][41]int{
	// L
	{0, 7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28, 28, 28, 30, 30, 26, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
	// M
	{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26, 26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28},
	// Q
	{0, 13, 22, 18, 26, 18, 24, 18, 22, 20, 24, 28, 26, 24, 20, 30, 24, 28, 28, 26, 30, 28, 30, 30, 30, 30, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
	// H
	{0, 17, 28, 22, 16, 22, 28, 26, 26, 24, 28, 24, 28, 22, 24, 24, 30, 28, 28, 26, 28, 30, 24, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
}

// ISO/IEC 18004 Table 9: number of error correction blocks for [levelIndex][version] (version 1..40).
var numECBlocks = [4][41]int{
	// L
	{0, 1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8, 8, 9, 9, 10, 12, 12, 12, 13, 14, 15, 16, 17, 18, 19, 19, 20, 21, 22, 24, 25},
	// M
	{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49},
	// Q
	{0, 1, 1, 2, 2, 4, 4, 6, 6, 8, 8, 8, 10, 12, 16, 12, 17, 16, 18, 21, 20, 23, 23, 25, 27, 29, 34, 34, 35, 38, 40, 43, 45, 48, 51, 53, 56, 59, 62, 65, 68},
	// H
	{0, 1, 1, 2, 4, 4, 4, 5, 6, 8, 8, 11, 11, 16, 16, 18, 16, 19, 21, 25, 25, 25, 34, 30, 32, 35, 37, 40, 42, 45, 48, 51, 54, 57, 60, 63, 66, 70, 74, 77, 81},
}

// GF(256) log/exp lookup tables for primitive polynomial 0x11D.
var (
	gfExp [512]byte
	gfLog [256]byte
)

func init() {
	x := 1
	for i := range 255 {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func gfDiv(a, b byte) byte {
	if b == 0 {
		panic("qrcode: division by zero in GF(256)")
	}
	if a == 0 {
		return 0
	}
	return gfExp[(int(gfLog[a])-int(gfLog[b])+255)%255]
}

// Code represents an encoded QR symbol.
type Code struct {
	Version int    `json:"version"`
	Size    int    `json:"size"`
	Level   Level  `json:"level"`
	Mask    int    `json:"mask"`
	Modules []bool `json:"modules"` // row-major Size*Size; true = dark
}

// At reports whether the module at (x, y) is dark.
func (c *Code) At(x, y int) bool {
	if x < 0 || y < 0 || x >= c.Size || y >= c.Size {
		return false
	}
	return c.Modules[y*c.Size+x]
}

// AlignmentCoords returns the alignment pattern center coordinates for version 1..40.
func AlignmentCoords(version int) []int {
	if version <= 1 {
		return nil
	}
	numAlign := version/7 + 2
	step := 26
	if version != 32 {
		step = ((version*4 + numAlign*2 + 1) / (numAlign*2 - 2)) * 2
	}
	coords := make([]int, numAlign)
	coords[0] = 6
	pos := version*4 + 10
	for i := numAlign - 1; i >= 1; i-- {
		coords[i] = pos
		pos -= step
	}
	return coords
}

// RawCodewords returns the total number of raw (data + EC) codewords for version 1..40.
func RawCodewords(version int) int {
	dim := 17 + 4*version
	bits := dim*dim - (192 + 2*(dim-16) + 31)
	if version >= 7 {
		bits -= 36
	}
	if version >= 2 {
		k := version/7 + 2
		bits -= (k*k-3)*25 - 2*(k-2)*5
	}
	return bits / 8
}

// DataCodewords returns the number of data codewords available for (version, levelIndex).
func DataCodewords(version, ecIdx int) int {
	return RawCodewords(version) - ecCodewordsPerBlock[ecIdx][version]*numECBlocks[ecIdx][version]
}

// ByteCapacity returns the maximum UTF-8 byte length that fits in Byte mode for (version, level).
func ByteCapacity(version int, level Level) (int, error) {
	if version < 1 || version > 40 {
		return 0, fmt.Errorf("invalid QR version %d", version)
	}
	ecIdx, err := levelIndex(level)
	if err != nil {
		return 0, err
	}
	dataBits := DataCodewords(version, ecIdx) * 8
	countBits := 8
	if version >= 10 {
		countBits = 16
	}
	return (dataBits - 4 - countBits) / 8, nil
}

// Encode encodes text as a QR Code using Byte mode (UTF-8) at the requested
// error correction level, selecting the smallest version (1..40) and lowest-
// penalty mask pattern (0..7).
func Encode(text string, level Level) (*Code, error) {
	return EncodeBytes([]byte(text), level)
}

// EncodeBytes encodes raw bytes as a QR Code in Byte mode.
func EncodeBytes(data []byte, level Level) (*Code, error) {
	if len(data) == 0 {
		return nil, errors.New("payload cannot be empty")
	}
	ecIdx, err := levelIndex(level)
	if err != nil {
		return nil, err
	}

	version := 0
	for v := 1; v <= 40; v++ {
		capBytes, _ := ByteCapacity(v, level)
		if len(data) <= capBytes {
			version = v
			break
		}
	}
	if version == 0 {
		maxCap, _ := ByteCapacity(40, level)
		return nil, fmt.Errorf("payload is %d bytes, exceeding the %d-byte limit for error correction %s", len(data), maxCap, level)
	}

	dataCW := buildDataCodewords(data, version, ecIdx)
	allCW := interleaveBlocks(dataCW, version, ecIdx)

	dim := 17 + 4*version
	base := make([]bool, dim*dim)
	isFunc := make([]bool, dim*dim)
	drawFunctionPatterns(base, isFunc, version, dim)
	drawCodewords(base, isFunc, allCW, dim)

	bestMask := 0
	bestPenalty := int(^uint(0) >> 1)
	var bestGrid []bool

	for mask := range 8 {
		grid := make([]bool, len(base))
		copy(grid, base)
		applyMask(grid, isFunc, dim, mask)
		drawFormatBits(grid, dim, ecIdx, mask)
		pen := penaltyScore(grid, dim)
		if pen < bestPenalty {
			bestPenalty = pen
			bestMask = mask
			bestGrid = grid
		}
	}

	return &Code{
		Version: version,
		Size:    dim,
		Level:   level,
		Mask:    bestMask,
		Modules: bestGrid,
	}, nil
}

type bitBuffer struct {
	bits []bool
}

func (b *bitBuffer) appendBits(val, length int) {
	for i := length - 1; i >= 0; i-- {
		b.bits = append(b.bits, (val>>i)&1 != 0)
	}
}

func buildDataCodewords(data []byte, version, ecIdx int) []byte {
	dataCap := DataCodewords(version, ecIdx)
	capBits := dataCap * 8
	var bb bitBuffer
	// Mode indicator: Byte mode = 0100
	bb.appendBits(0b0100, 4)
	countBits := 8
	if version >= 10 {
		countBits = 16
	}
	bb.appendBits(len(data), countBits)
	for _, b := range data {
		bb.appendBits(int(b), 8)
	}
	// Terminator: up to 4 zero bits.
	term := min(4, capBits-len(bb.bits))
	bb.appendBits(0, term)
	// Pad to byte boundary.
	for len(bb.bits)%8 != 0 {
		bb.bits = append(bb.bits, false)
	}
	out := make([]byte, 0, dataCap)
	for i := 0; i < len(bb.bits); i += 8 {
		var v byte
		for j := range 8 {
			if bb.bits[i+j] {
				v |= 1 << (7 - j)
			}
		}
		out = append(out, v)
	}
	// Alternating pad bytes 0xEC, 0x11.
	pad := [2]byte{0xEC, 0x11}
	for i := 0; len(out) < dataCap; i++ {
		out = append(out, pad[i&1])
	}
	return out
}

func rsGeneratorPoly(degree int) []byte {
	gen := []byte{1}
	for i := range degree {
		next := make([]byte, len(gen)+1)
		root := gfExp[i]
		for j, coef := range gen {
			next[j] ^= coef
			next[j+1] ^= gfMul(coef, root)
		}
		gen = next
	}
	return gen[1:] // drop leading 1
}

func rsRemainder(data, gen []byte) []byte {
	rem := make([]byte, len(gen))
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[len(rem)-1] = 0
		if factor != 0 {
			for i, g := range gen {
				rem[i] ^= gfMul(g, factor)
			}
		}
	}
	return rem
}

func interleaveBlocks(data []byte, version, ecIdx int) []byte {
	rawCW := RawCodewords(version)
	nBlocks := numECBlocks[ecIdx][version]
	ecLen := ecCodewordsPerBlock[ecIdx][version]
	numLong := rawCW % nBlocks
	numShort := nBlocks - numLong
	shortBlockLen := rawCW / nBlocks
	shortDataLen := shortBlockLen - ecLen

	gen := rsGeneratorPoly(ecLen)
	dataBlocks := make([][]byte, nBlocks)
	ecBlocks := make([][]byte, nBlocks)

	offset := 0
	for i := range nBlocks {
		dLen := shortDataLen
		if i >= numShort {
			dLen++
		}
		blk := data[offset : offset+dLen]
		offset += dLen
		dataBlocks[i] = blk
		ecBlocks[i] = rsRemainder(blk, gen)
	}

	out := make([]byte, 0, rawCW)
	maxDataLen := shortDataLen
	if numLong > 0 {
		maxDataLen++
	}
	for i := range maxDataLen {
		for b := range nBlocks {
			if i < len(dataBlocks[b]) {
				out = append(out, dataBlocks[b][i])
			}
		}
	}
	for i := range ecLen {
		for b := range nBlocks {
			out = append(out, ecBlocks[b][i])
		}
	}
	return out
}

func drawFunctionPatterns(grid, isFunc []bool, version, dim int) {
	set := func(x, y int, dark bool) {
		if x >= 0 && y >= 0 && x < dim && y < dim {
			grid[y*dim+x] = dark
			isFunc[y*dim+x] = true
		}
	}

	// Timing patterns.
	for i := range dim {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}

	// Three finder patterns + 1-module white separators.
	drawFinder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				dist := max(absInt(dx), absInt(dy))
				set(cx+dx, cy+dy, dist != 2 && dist != 4)
			}
		}
	}
	drawFinder(3, 3)
	drawFinder(dim-4, 3)
	drawFinder(3, dim-4)

	// Alignment patterns.
	align := AlignmentCoords(version)
	for i, cy := range align {
		for j, cx := range align {
			if (i == 0 && j == 0) || (i == 0 && j == len(align)-1) || (i == len(align)-1 && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					dist := max(absInt(dx), absInt(dy))
					set(cx+dx, cy+dy, dist != 1)
				}
			}
		}
	}

	// Reserve format info strips & dark module.
	for i := range 9 {
		if i != 6 {
			set(8, i, false)
			set(i, 8, false)
		}
	}
	for i := range 8 {
		set(dim-1-i, 8, false)
		set(8, dim-1-i, false)
	}
	set(8, dim-8, true) // always dark

	// Version info for v >= 7.
	if version >= 7 {
		bits := versionInfoBits(version)
		for i := range 18 {
			dark := (bits>>i)&1 != 0
			a := dim - 11 + i%3
			b := i / 3
			set(a, b, dark)
			set(b, a, dark)
		}
	}
}

func formatInfoBits(ecIdx, mask int) int {
	data := (formatBits[ecIdx] << 3) | mask
	rem := data
	for range 10 {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	return ((data << 10) | rem) ^ 0x5412
}

func versionInfoBits(version int) int {
	rem := version
	for range 12 {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	return (version << 12) | rem
}

func drawFormatBits(grid []bool, dim, ecIdx, mask int) {
	bits := formatInfoBits(ecIdx, mask)
	// Copy 1: around top-left finder.
	// Row 8: cols 0..5, 7, 8 carry bits 14..7.
	// Col 8: rows 7, 5..0 carry bits 6..0.
	for i := range 6 {
		grid[8*dim+i] = (bits>>(14-i))&1 != 0
	}
	grid[8*dim+7] = (bits>>8)&1 != 0
	grid[8*dim+8] = (bits>>7)&1 != 0
	grid[7*dim+8] = (bits>>6)&1 != 0
	for i := range 6 {
		grid[(5-i)*dim+8] = (bits>>(5-i))&1 != 0
	}

	// Copy 2: bottom-left (col 8, rows dim-1..dim-7 -> bits 14..8)
	// and top-right (row 8, cols dim-8..dim-1 -> bits 7..0).
	for i := range 7 {
		grid[(dim-1-i)*dim+8] = (bits>>(14-i))&1 != 0
	}
	for i := range 8 {
		grid[8*dim+(dim-8+i)] = (bits>>(7-i))&1 != 0
	}
	grid[(dim-8)*dim+8] = true
}

func drawCodewords(grid, isFunc []bool, codewords []byte, dim int) {
	bitIdx := 0
	totalBits := len(codewords) * 8
	upward := true
	for right := dim - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range dim {
			y := vert
			if upward {
				y = dim - 1 - vert
			}
			for j := range 2 {
				x := right - j
				if !isFunc[y*dim+x] {
					dark := false
					if bitIdx < totalBits {
						dark = (codewords[bitIdx>>3]>>(7-(bitIdx&7)))&1 != 0
						bitIdx++
					}
					grid[y*dim+x] = dark
				}
			}
		}
		upward = !upward
	}
}

func maskBit(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (y/2+x/3)%2 == 0
	case 5:
		return (x*y)%2+(x*y)%3 == 0
	case 6:
		return ((x*y)%2+(x*y)%3)%2 == 0
	case 7:
		return ((x+y)%2+(x*y)%3)%2 == 0
	default:
		return false
	}
}

func applyMask(grid, isFunc []bool, dim, mask int) {
	for y := range dim {
		for x := range dim {
			if !isFunc[y*dim+x] && maskBit(mask, x, y) {
				grid[y*dim+x] = !grid[y*dim+x]
			}
		}
	}
}

func penaltyScore(grid []bool, dim int) int {
	score := 0

	// N1: adjacent modules in row/column in same color (5+ -> 3 + (len - 5))
	for y := range dim {
		runColor := grid[y*dim]
		runLen := 1
		for x := 1; x < dim; x++ {
			c := grid[y*dim+x]
			if c == runColor {
				runLen++
			} else {
				if runLen >= 5 {
					score += 3 + (runLen - 5)
				}
				runColor = c
				runLen = 1
			}
		}
		if runLen >= 5 {
			score += 3 + (runLen - 5)
		}
	}
	for x := range dim {
		runColor := grid[x]
		runLen := 1
		for y := 1; y < dim; y++ {
			c := grid[y*dim+x]
			if c == runColor {
				runLen++
			} else {
				if runLen >= 5 {
					score += 3 + (runLen - 5)
				}
				runColor = c
				runLen = 1
			}
		}
		if runLen >= 5 {
			score += 3 + (runLen - 5)
		}
	}

	// N2: 2x2 blocks of same color (+3 each)
	for y := range dim - 1 {
		for x := range dim - 1 {
			c0 := grid[y*dim+x]
			c1 := grid[y*dim+x+1]
			c2 := grid[(y+1)*dim+x]
			c3 := grid[(y+1)*dim+x+1]
			if c0 == c1 && c1 == c2 && c2 == c3 {
				score += 3
			}
		}
	}

	// N3: finder-like 1:1:3:1:1 patterns preceded or followed by 4 light modules (+40 each)
	matchN3 := func(vals []bool) int {
		hits := 0
		for i := 0; i <= len(vals)-11; i++ {
			// 10111010000
			if vals[i] && !vals[i+1] && vals[i+2] && vals[i+3] && vals[i+4] && !vals[i+5] && vals[i+6] &&
				!vals[i+7] && !vals[i+8] && !vals[i+9] && !vals[i+10] {
				hits++
			}
			// 00001011101
			if !vals[i] && !vals[i+1] && !vals[i+2] && !vals[i+3] && vals[i+4] && !vals[i+5] && vals[i+6] &&
				vals[i+7] && vals[i+8] && !vals[i+9] && vals[i+10] {
				hits++
			}
		}
		return hits * 40
	}
	line := make([]bool, dim)
	for y := range dim {
		copy(line, grid[y*dim:(y+1)*dim])
		score += matchN3(line)
	}
	for x := range dim {
		for y := range dim {
			line[y] = grid[y*dim+x]
		}
		score += matchN3(line)
	}

	// N4: dark module balance
	dark := 0
	for _, m := range grid {
		if m {
			dark++
		}
	}
	total := dim * dim
	k := absInt(dark*20-total*10) / total
	score += k * 10
	return score
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// ToSVGPath builds a compact single-path SVG `d` string for all dark modules,
// offset by the quiet-zone margin.
func (c *Code) ToSVGPath(margin int) string {
	if margin < 0 {
		margin = 0
	}
	var b strings.Builder
	for y := range c.Size {
		for x := range c.Size {
			if c.Modules[y*c.Size+x] {
				fmt.Fprintf(&b, "M%d,%dh1v1h-1z", x+margin, y+margin)
			}
		}
	}
	return b.String()
}

// ToSVG renders the QR code as a standalone scalable SVG string.
func (c *Code) ToSVG(margin int, fg, bg string) string {
	if margin < 0 {
		margin = 4
	}
	if fg == "" {
		fg = "#000000"
	}
	if bg == "" {
		bg = "#ffffff"
	}
	total := c.Size + 2*margin
	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill=%q/><path d=%q fill=%q/></svg>`,
		total, total, bg, c.ToSVGPath(margin), fg,
	)
}

// --- Payload presets ---------------------------------------------------------

// FormatWiFi formats a standard QR Wi-Fi payload string.
func FormatWiFi(ssid, password, security string, hidden bool) (string, error) {
	if strings.TrimSpace(ssid) == "" {
		return "", errors.New("Wi-Fi SSID cannot be empty")
	}
	sec := strings.ToUpper(strings.TrimSpace(security))
	switch sec {
	case "", "WPA", "WPA2", "WPA3":
		sec = "WPA"
	case "WEP":
		sec = "WEP"
	case "NOPASS", "NONE":
		sec = "nopass"
	default:
		return "", fmt.Errorf("unsupported Wi-Fi security type %q", security)
	}
	esc := func(s string) string {
		r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`)
		return r.Replace(s)
	}
	var b strings.Builder
	b.WriteString("WIFI:T:")
	b.WriteString(sec)
	b.WriteString(";S:")
	b.WriteString(esc(ssid))
	b.WriteString(";")
	if sec != "nopass" && password != "" {
		b.WriteString("P:")
		b.WriteString(esc(password))
		b.WriteString(";")
	}
	if hidden {
		b.WriteString("H:true;")
	}
	b.WriteString(";")
	return b.String(), nil
}

// Contact holds fields for a vCard 3.0 QR payload.
type Contact struct {
	Name  string `json:"name"`
	Org   string `json:"org"`
	Phone string `json:"phone"`
	Email string `json:"email"`
	URL   string `json:"url"`
}

// FormatVCard formats a vCard 3.0 QR payload.
func FormatVCard(c Contact) (string, error) {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		return "", errors.New("contact name cannot be empty")
	}
	clean := func(s string) string {
		s = strings.ReplaceAll(s, "\r", "")
		s = strings.ReplaceAll(s, "\n", " ")
		return strings.TrimSpace(s)
	}
	var lines []string
	lines = append(lines, "BEGIN:VCARD", "VERSION:3.0", "FN:"+clean(name))
	if org := clean(c.Org); org != "" {
		lines = append(lines, "ORG:"+org)
	}
	if phone := clean(c.Phone); phone != "" {
		lines = append(lines, "TEL:"+phone)
	}
	if email := clean(c.Email); email != "" {
		lines = append(lines, "EMAIL:"+email)
	}
	if u := clean(c.URL); u != "" {
		lines = append(lines, "URL:"+u)
	}
	lines = append(lines, "END:VCARD")
	return strings.Join(lines, "\n"), nil
}

// FormatEmail formats a mailto: QR payload.
func FormatEmail(to, subject, body string) (string, error) {
	to = strings.TrimSpace(to)
	if to == "" {
		return "", errors.New("email address cannot be empty")
	}
	var params []string
	if subject != "" {
		params = append(params, "subject="+encodeURIComponent(subject))
	}
	if body != "" {
		params = append(params, "body="+encodeURIComponent(body))
	}
	if len(params) == 0 {
		return "mailto:" + to, nil
	}
	return "mailto:" + to + "?" + strings.Join(params, "&"), nil
}

// encodeURIComponent matches JavaScript's encodeURIComponent for exact parity.
func encodeURIComponent(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		isUnreserved := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '!' || c == '~' || c == '*' || c == '\'' || c == '(' || c == ')'
		if isUnreserved {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0F])
		}
	}
	return b.String()
}
