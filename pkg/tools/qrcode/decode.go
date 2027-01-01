package qrcode

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strings"
)

// DecodedResult holds the result of decoding a QR matrix or RGBA image.
type DecodedResult struct {
	Text    string `json:"text"`
	Version int    `json:"version"`
	Level   Level  `json:"level"`
	Mask    int    `json:"mask"`
}

// DecodeMatrix decodes a dim x dim boolean QR matrix (true = dark).
func DecodeMatrix(modules []bool, dim int) (*DecodedResult, error) {
	if dim < 21 || dim > 177 || (dim-17)%4 != 0 || len(modules) != dim*dim {
		return nil, fmt.Errorf("invalid QR matrix dimension %d", dim)
	}
	version := (dim - 17) / 4

	// Read both copies of 15-bit format info and pick closest valid BCH codeword.
	var copy1, copy2 int
	for i := range 6 {
		if modules[8*dim+i] {
			copy1 |= 1 << (14 - i)
		}
	}
	if modules[8*dim+7] {
		copy1 |= 1 << 8
	}
	if modules[8*dim+8] {
		copy1 |= 1 << 7
	}
	if modules[7*dim+8] {
		copy1 |= 1 << 6
	}
	for i := range 6 {
		if modules[(5-i)*dim+8] {
			copy1 |= 1 << (5 - i)
		}
	}

	for i := range 7 {
		if modules[(dim-1-i)*dim+8] {
			copy2 |= 1 << (14 - i)
		}
	}
	for i := range 8 {
		if modules[8*dim+(dim-8+i)] {
			copy2 |= 1 << (7 - i)
		}
	}

	ecIdx, mask, err := matchFormatBits(copy1, copy2)
	if err != nil {
		return nil, err
	}

	// Mark function pattern positions.
	dummy := make([]bool, dim*dim)
	isFunc := make([]bool, dim*dim)
	drawFunctionPatterns(dummy, isFunc, version, dim)

	// Extract raw codewords in reverse zigzag order, unmasking data modules.
	rawCWCount := RawCodewords(version)
	rawCW := make([]byte, rawCWCount)
	bitIdx := 0
	totalBits := rawCWCount * 8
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
					if bitIdx < totalBits {
						dark := modules[y*dim+x]
						if maskBit(mask, x, y) {
							dark = !dark
						}
						if dark {
							rawCW[bitIdx>>3] |= 1 << (7 - (bitIdx & 7))
						}
						bitIdx++
					}
				}
			}
		}
		upward = !upward
	}

	dataCW, err := deinterleaveAndCorrect(rawCW, version, ecIdx)
	if err != nil {
		return nil, err
	}

	text, err := decodeDataSegments(dataCW, version)
	if err != nil {
		return nil, err
	}

	levels := [4]Level{LevelL, LevelM, LevelQ, LevelH}
	return &DecodedResult{
		Text:    text,
		Version: version,
		Level:   levels[ecIdx],
		Mask:    mask,
	}, nil
}

func matchFormatBits(copy1, copy2 int) (ecIdx, mask int, err error) {
	bestDist := 99
	bestEC, bestMask := -1, -1
	for ec := range 4 {
		for m := range 8 {
			target := formatInfoBits(ec, m)
			d1 := bits.OnesCount(uint(copy1 ^ target))
			d2 := bits.OnesCount(uint(copy2 ^ target))
			d := min(d1, d2)
			if d < bestDist {
				bestDist = d
				bestEC = ec
				bestMask = m
			}
		}
	}
	if bestDist > 3 {
		return 0, 0, errors.New("unreadable QR format information")
	}
	return bestEC, bestMask, nil
}

func deinterleaveAndCorrect(rawCW []byte, version, ecIdx int) ([]byte, error) {
	rawCount := RawCodewords(version)
	nBlocks := numECBlocks[ecIdx][version]
	ecLen := ecCodewordsPerBlock[ecIdx][version]
	numLong := rawCount % nBlocks
	numShort := nBlocks - numLong
	shortBlockLen := rawCount / nBlocks
	shortDataLen := shortBlockLen - ecLen

	dataBlocks := make([][]byte, nBlocks)
	ecBlocks := make([][]byte, nBlocks)
	for b := range nBlocks {
		dLen := shortDataLen
		if b >= numShort {
			dLen++
		}
		dataBlocks[b] = make([]byte, dLen)
		ecBlocks[b] = make([]byte, ecLen)
	}

	pos := 0
	maxDataLen := shortDataLen
	if numLong > 0 {
		maxDataLen++
	}
	for i := range maxDataLen {
		for b := range nBlocks {
			if i < len(dataBlocks[b]) {
				dataBlocks[b][i] = rawCW[pos]
				pos++
			}
		}
	}
	for i := range ecLen {
		for b := range nBlocks {
			ecBlocks[b][i] = rawCW[pos]
			pos++
		}
	}

	out := make([]byte, 0, DataCodewords(version, ecIdx))
	for b := range nBlocks {
		cw := make([]byte, len(dataBlocks[b])+ecLen)
		copy(cw, dataBlocks[b])
		copy(cw[len(dataBlocks[b]):], ecBlocks[b])
		if err := rsCorrect(cw, ecLen); err != nil {
			return nil, fmt.Errorf("Reed-Solomon correction failed: %w", err)
		}
		out = append(out, cw[:len(dataBlocks[b])]...)
	}
	return out, nil
}

// rsCorrect corrects up to ecLen/2 byte errors in-place in cw (data || ec)
// using Berlekamp-Massey, Chien search, and Forney's algorithm over GF(256).
func rsCorrect(cw []byte, ecLen int) error {
	n := len(cw)
	synd := make([]byte, ecLen)
	hasErr := false
	for i := range ecLen {
		var s byte
		alpha := gfExp[i]
		for _, c := range cw {
			s = gfMul(s, alpha) ^ c
		}
		synd[i] = s
		if s != 0 {
			hasErr = true
		}
	}
	if !hasErr {
		return nil
	}

	// Berlekamp-Massey algorithm for error locator polynomial C(x).
	C := []byte{1}
	B := []byte{1}
	L := 0
	m := 1
	b := byte(1)

	for r := range ecLen {
		d := synd[r]
		for i := 1; i <= L; i++ {
			d ^= gfMul(C[i], synd[r-i])
		}
		if d == 0 {
			m++
			continue
		}
		T := slices.Clone(C)
		coef := gfDiv(d, b)
		if len(C) < len(B)+m {
			grown := make([]byte, len(B)+m)
			copy(grown, C)
			C = grown
		}
		for i := range len(B) {
			C[i+m] ^= gfMul(coef, B[i])
		}
		if 2*L <= r {
			L = r + 1 - L
			B = T
			b = d
			m = 1
		} else {
			m++
		}
	}

	if L > ecLen/2 {
		return errors.New("too many errors to correct")
	}

	// Chien search: find positions j where C(alpha^-j) == 0.
	// Polynomial index j corresponds to cw[n-1-j].
	errPos := make([]int, 0, L)
	for j := range n {
		invX := gfExp[(255-(j%255))%255]
		var val byte
		p := byte(1)
		for _, ci := range C {
			val ^= gfMul(ci, p)
			p = gfMul(p, invX)
		}
		if val == 0 {
			errPos = append(errPos, j)
		}
	}
	if len(errPos) != L {
		return errors.New("error locator roots do not match degree")
	}

	// Error evaluator polynomial Omega(x) = (S(x) * C(x)) mod x^ecLen.
	omega := make([]byte, ecLen)
	for i := range ecLen {
		for j := 0; j < len(C) && i+j < ecLen; j++ {
			omega[i+j] ^= gfMul(synd[i], C[j])
		}
	}

	// Forney's algorithm: e_k = X_k * Omega(X_k^-1) / C'(X_k^-1).
	for _, j := range errPos {
		invX := gfExp[(255-(j%255))%255]
		var num byte
		p := byte(1)
		for _, wi := range omega {
			num ^= gfMul(wi, p)
			p = gfMul(p, invX)
		}
		var den byte
		p = 1
		for i := 1; i < len(C); i += 2 {
			den ^= gfMul(C[i], p)
			p = gfMul(p, gfMul(invX, invX))
		}
		if den == 0 {
			return errors.New("degenerate error locator derivative")
		}
		// X_k = alpha^j; note QR uses FCR = 0 so e_k = X_k * Omega(X_k^-1) / C'(X_k^-1)?
		// Wait: with S_i = R(alpha^i) for i=0..ecLen-1 (FCR = 0):
		// Omega(x) = sum e_k * X_k^0 * prod_{l!=k}(1 - X_l x) -> Omega(X_k^-1) = e_k * prod_{l!=k}(1 - X_l/X_k).
		// C'(x) = sum (-X_m) prod_{l!=m}(1 - X_l x) -> C'(X_k^-1) = X_k * prod_{l!=k}(1 - X_l/X_k).
		// Therefore e_k = X_k * Omega(X_k^-1) / C'(X_k^-1) when FCR=1, and e_k = X_k * ... wait:
		// Let's verify algebraically!
		// S(x) = sum_{i>=0} S_i x^i = sum_k e_k / (1 - X_k x).
		// C(x) = prod_k (1 - X_k x).
		// Omega(x) = S(x)*C(x) = sum_k e_k * prod_{l!=k} (1 - X_l x).
		// C'(x) (formal derivative in char 2) = sum_k X_k * prod_{l!=k} (1 - X_l x).
		// So C'(X_k^-1) = X_k * prod_{l!=k} (1 - X_l * X_k^-1).
		// And Omega(X_k^-1) = e_k * prod_{l!=k} (1 - X_l * X_k^-1).
		// Therefore: e_k = X_k * Omega(X_k^-1) / C'(X_k^-1)!!
		xPos := gfExp[j%255]
		mag := gfMul(xPos, gfDiv(num, den))
		cw[n-1-j] ^= mag
	}

	// Verify syndromes are all zero after correction.
	for i := range ecLen {
		var s byte
		alpha := gfExp[i]
		for _, c := range cw {
			s = gfMul(s, alpha) ^ c
		}
		if s != 0 {
			return errors.New("post-correction syndrome non-zero")
		}
	}
	return nil
}

type bitReader struct {
	data []byte
	pos  int
}

func (r *bitReader) remaining() int {
	return len(r.data)*8 - r.pos
}

func (r *bitReader) read(n int) (int, error) {
	if n > r.remaining() {
		return 0, errors.New("unexpected end of QR data stream")
	}
	val := 0
	for range n {
		bit := (r.data[r.pos>>3] >> (7 - (r.pos & 7))) & 1
		val = (val << 1) | int(bit)
		r.pos++
	}
	return val, nil
}

const alphanumericTable = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

func countBits(mode, version int) int {
	tier := 0
	if version >= 10 && version <= 26 {
		tier = 1
	} else if version >= 27 {
		tier = 2
	}
	switch mode {
	case 0b0001: // Numeric
		return [3]int{10, 12, 14}[tier]
	case 0b0010: // Alphanumeric
		return [3]int{9, 11, 13}[tier]
	case 0b0100: // Byte
		return [3]int{8, 16, 16}[tier]
	default:
		return 0
	}
}

func decodeDataSegments(data []byte, version int) (string, error) {
	br := &bitReader{data: data}
	var out []byte
	for br.remaining() >= 4 {
		mode, err := br.read(4)
		if err != nil {
			return "", err
		}
		switch mode {
		case 0b0000: // Terminator
			return string(out), nil
		case 0b0111: // ECI assignment
			first, err := br.read(8)
			if err != nil {
				return "", err
			}
			if first&0x80 != 0 {
				if first&0xC0 == 0x80 {
					if _, err := br.read(8); err != nil {
						return "", err
					}
				} else if first&0xE0 == 0xC0 {
					if _, err := br.read(16); err != nil {
						return "", err
					}
				}
			}
		case 0b0100: // Byte mode
			n, err := br.read(countBits(mode, version))
			if err != nil {
				return "", err
			}
			for range n {
				b, err := br.read(8)
				if err != nil {
					return "", err
				}
				out = append(out, byte(b))
			}
		case 0b0001: // Numeric mode
			n, err := br.read(countBits(mode, version))
			if err != nil {
				return "", err
			}
			for n >= 3 {
				v, err := br.read(10)
				if err != nil || v >= 1000 {
					return "", errors.New("invalid numeric segment")
				}
				out = append(out, byte('0'+v/100), byte('0'+(v/10)%10), byte('0'+v%10))
				n -= 3
			}
			switch n {
			case 2:
				v, err := br.read(7)
				if err != nil || v >= 100 {
					return "", errors.New("invalid numeric segment")
				}
				out = append(out, byte('0'+v/10), byte('0'+v%10))
			case 1:
				v, err := br.read(4)
				if err != nil || v >= 10 {
					return "", errors.New("invalid numeric segment")
				}
				out = append(out, byte('0'+v))
			}
		case 0b0010: // Alphanumeric mode
			n, err := br.read(countBits(mode, version))
			if err != nil {
				return "", err
			}
			for n >= 2 {
				v, err := br.read(11)
				if err != nil || v >= 45*45 {
					return "", errors.New("invalid alphanumeric segment")
				}
				out = append(out, alphanumericTable[v/45], alphanumericTable[v%45])
				n -= 2
			}
			if n == 1 {
				v, err := br.read(6)
				if err != nil || v >= 45 {
					return "", errors.New("invalid alphanumeric segment")
				}
				out = append(out, alphanumericTable[v])
			}
		default:
			return "", fmt.Errorf("unsupported QR segment mode 0b%04b", mode)
		}
	}
	return string(out), nil
}

// --- RGBA Image Decoder (Finder pattern localization + perspective sampling) ---

type finderCandidate struct {
	x, y    float64
	modSize float64
	count   int
}

// DecodeRGBA locates and decodes a QR code from an RGBA pixel buffer (4 bytes per pixel).
func DecodeRGBA(rgba []byte, width, height int) (*DecodedResult, error) {
	if width < 21 || height < 21 || len(rgba) < width*height*4 {
		return nil, errors.New("image is too small or invalid to contain a QR code")
	}

	luma := make([]uint8, width*height)
	var hist [256]int
	for i := range width * height {
		p := i * 4
		r, g, b, a := int(rgba[p]), int(rgba[p+1]), int(rgba[p+2]), int(rgba[p+3])
		// Alpha-composite onto white background.
		if a < 255 {
			r = (r*a + 255*(255-a)) / 255
			g = (g*a + 255*(255-a)) / 255
			b = (b*a + 255*(255-a)) / 255
		}
		y := uint8((299*r + 587*g + 114*b + 500) / 1000)
		luma[i] = y
		hist[y]++
	}

	thresh := otsuThreshold(&hist, width*height)
	bin := make([]bool, width*height)
	for i, v := range luma {
		bin[i] = v < thresh
	}

	if res, err := decodeBinaryImage(bin, width, height); err == nil {
		return res, nil
	}

	// Retry with inverted polarity (supports white-on-dark QR codes).
	for i := range bin {
		bin[i] = !bin[i]
	}
	if res, err := decodeBinaryImage(bin, width, height); err == nil {
		return res, nil
	}

	return nil, errors.New("no readable QR code found in this image")
}

func otsuThreshold(hist *[256]int, total int) uint8 {
	var sum float64
	for i, c := range hist {
		sum += float64(i * c)
	}
	var sumB float64
	wB := 0
	maxVar := -1.0
	bestStart := 128
	bestEnd := 128
	for t := range 256 {
		wB += hist[t]
		if wB == 0 {
			continue
		}
		wF := total - wB
		if wF == 0 {
			break
		}
		sumB += float64(t * hist[t])
		mB := sumB / float64(wB)
		mF := (sum - sumB) / float64(wF)
		diff := mB - mF
		between := float64(wB) * float64(wF) * diff * diff
		if between > maxVar+1e-9 {
			maxVar = between
			bestStart = t
			bestEnd = t
		} else if math.Abs(between-maxVar) <= 1e-9 {
			bestEnd = t
		}
	}
	return uint8((bestStart + bestEnd + 1) / 2)
}

func checkRatio11311(state [5]int) (float64, bool) {
	total := state[0] + state[1] + state[2] + state[3] + state[4]
	if total < 7 {
		return 0, false
	}
	unit := float64(total) / 7.0
	tol := unit * 0.55
	if math.Abs(float64(state[0])-unit) < tol &&
		math.Abs(float64(state[1])-unit) < tol &&
		math.Abs(float64(state[2])-3*unit) < 3*tol &&
		math.Abs(float64(state[3])-unit) < tol &&
		math.Abs(float64(state[4])-unit) < tol {
		return unit, true
	}
	return 0, false
}

func crossCheckVertical(bin []bool, w, h, startY, cx, maxRun int) (float64, float64, bool) {
	var s [5]int
	y := startY
	for y >= 0 && bin[y*w+cx] {
		s[2]++
		y--
	}
	if y < 0 || s[2] > maxRun*2 {
		return 0, 0, false
	}
	for y >= 0 && !bin[y*w+cx] && s[1] <= maxRun {
		s[1]++
		y--
	}
	if y < 0 || s[1] > maxRun {
		return 0, 0, false
	}
	for y >= 0 && bin[y*w+cx] && s[0] <= maxRun {
		s[0]++
		y--
	}
	if s[0] > maxRun {
		return 0, 0, false
	}
	y = startY + 1
	for y < h && bin[y*w+cx] {
		s[2]++
		y++
	}
	if y >= h || s[2] > maxRun*2 {
		return 0, 0, false
	}
	for y < h && !bin[y*w+cx] && s[3] <= maxRun {
		s[3]++
		y++
	}
	if y >= h || s[3] > maxRun {
		return 0, 0, false
	}
	for y < h && bin[y*w+cx] && s[4] <= maxRun {
		s[4]++
		y++
	}
	if s[4] > maxRun {
		return 0, 0, false
	}
	unit, ok := checkRatio11311(s)
	if !ok {
		return 0, 0, false
	}
	cy := float64(y-s[4]-s[3]) - float64(s[2])/2.0
	return cy, unit, true
}

func crossCheckHorizontal(bin []bool, w, startX, cy, maxRun int) (float64, float64, bool) {
	var s [5]int
	x := startX
	for x >= 0 && bin[cy*w+x] {
		s[2]++
		x--
	}
	if x < 0 || s[2] > maxRun*2 {
		return 0, 0, false
	}
	for x >= 0 && !bin[cy*w+x] && s[1] <= maxRun {
		s[1]++
		x--
	}
	if x < 0 || s[1] > maxRun {
		return 0, 0, false
	}
	for x >= 0 && bin[cy*w+x] && s[0] <= maxRun {
		s[0]++
		x--
	}
	if s[0] > maxRun {
		return 0, 0, false
	}
	x = startX + 1
	for x < w && bin[cy*w+x] {
		s[2]++
		x++
	}
	if x >= w || s[2] > maxRun*2 {
		return 0, 0, false
	}
	for x < w && !bin[cy*w+x] && s[3] <= maxRun {
		s[3]++
		x++
	}
	if x >= w || s[3] > maxRun {
		return 0, 0, false
	}
	for x < w && bin[cy*w+x] && s[4] <= maxRun {
		s[4]++
		x++
	}
	if s[4] > maxRun {
		return 0, 0, false
	}
	unit, ok := checkRatio11311(s)
	if !ok {
		return 0, 0, false
	}
	cx := float64(x-s[4]-s[3]) - float64(s[2])/2.0
	return cx, unit, true
}

func findFinderPatterns(bin []bool, w, h int) []finderCandidate {
	var cands []finderCandidate
	step := max(1, min(w, h)/250)

	addCand := func(cx, cy, unit float64) {
		for i := range cands {
			c := &cands[i]
			if math.Abs(c.x-cx) <= unit*2.5 && math.Abs(c.y-cy) <= unit*2.5 && math.Abs(c.modSize-unit) <= max(1.5, unit*0.5) {
				n := float64(c.count + 1)
				c.x = (c.x*float64(c.count) + cx) / n
				c.y = (c.y*float64(c.count) + cy) / n
				c.modSize = (c.modSize*float64(c.count) + unit) / n
				c.count++
				return
			}
		}
		cands = append(cands, finderCandidate{x: cx, y: cy, modSize: unit, count: 1})
	}

	for y := 0; y < h; y += step {
		var s [5]int
		cur := 0
		for x := range w {
			if bin[y*w+x] {
				if cur&1 == 1 {
					cur++
				}
				s[cur]++
			} else {
				if cur&1 == 0 {
					if cur == 4 {
						if unit, ok := checkRatio11311(s); ok {
							cx := float64(x-s[4]-s[3]) - float64(s[2])/2.0
							if cy, vUnit, ok := crossCheckVertical(bin, w, h, y, int(math.Round(cx)), s[2]); ok {
								if rcx, hUnit, ok := crossCheckHorizontal(bin, w, int(math.Round(cx)), int(math.Round(cy)), s[2]); ok {
									addCand(rcx, cy, (unit+vUnit+hUnit)/3.0)
								}
							}
						}
						s[0], s[1], s[2], s[3], s[4] = s[2], s[3], s[4], 1, 0
						cur = 3
					} else {
						cur++
						s[cur]++
					}
				} else {
					s[cur]++
				}
			}
		}
		if cur == 4 {
			if unit, ok := checkRatio11311(s); ok {
				cx := float64(w-s[4]-s[3]) - float64(s[2])/2.0
				if cy, vUnit, ok := crossCheckVertical(bin, w, h, y, int(math.Round(cx)), s[2]); ok {
					if rcx, hUnit, ok := crossCheckHorizontal(bin, w, int(math.Round(cx)), int(math.Round(cy)), s[2]); ok {
						addCand(rcx, cy, (unit+vUnit+hUnit)/3.0)
					}
				}
			}
		}
	}

	slices.SortFunc(cands, func(a, b finderCandidate) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return 0
	})
	return cands
}

func dist2D(a, b finderCandidate) float64 {
	return math.Hypot(a.x-b.x, a.y-b.y)
}

func orderThreeFinders(a, b, c finderCandidate) (tl, tr, bl finderCandidate) {
	ab := dist2D(a, b)
	bc := dist2D(b, c)
	ca := dist2D(c, a)
	var p1, p2 finderCandidate
	switch {
	case ab >= bc && ab >= ca:
		tl, p1, p2 = c, a, b
	case bc >= ab && bc >= ca:
		tl, p1, p2 = a, b, c
	default:
		tl, p1, p2 = b, c, a
	}
	// Cross product (p1 - tl) x (p2 - tl): in image coords (+Y down),
	// (TR - TL) x (BL - TL) > 0.
	cross := (p1.x-tl.x)*(p2.y-tl.y) - (p1.y-tl.y)*(p2.x-tl.x)
	if cross > 0 {
		return tl, p1, p2
	}
	return tl, p2, p1
}

func decodeBinaryImage(bin []bool, w, h int) (*DecodedResult, error) {
	cands := findFinderPatterns(bin, w, h)
	if len(cands) < 3 {
		return nil, errors.New("fewer than 3 finder patterns")
	}

	// Keep top 8 candidates to evaluate triples.
	if len(cands) > 8 {
		cands = cands[:8]
	}

	for i := 0; i < len(cands); i++ {
		for j := i + 1; j < len(cands); j++ {
			for k := j + 1; k < len(cands); k++ {
				tl, tr, bl := orderThreeFinders(cands[i], cands[j], cands[k])
				dTop := dist2D(tl, tr)
				dLeft := dist2D(tl, bl)
				if dTop < 10 || dLeft < 10 {
					continue
				}
				ratio := dTop / dLeft
				if ratio < 0.75 || ratio > 1.33 {
					continue
				}
				avgMod := (tl.modSize + tr.modSize + bl.modSize) / 3.0
				estDim := int(math.Round(((dTop+dLeft)/2.0)/avgMod)) + 7
				// Snap to nearest valid 4*v+17 and try adjacent versions too.
				baseV := max(1, min(40, int(math.Round(float64(estDim-17)/4.0))))
				for _, dv := range []int{0, -1, 1} {
					v := baseV + dv
					if v < 1 || v > 40 {
						continue
					}
					dim := 17 + 4*v
					grid := sampleAffine(bin, w, h, tl, tr, bl, dim)
					if res, err := DecodeMatrix(grid, dim); err == nil {
						return res, nil
					}
				}
			}
		}
	}
	return nil, errors.New("unable to decode QR matrix from candidates")
}

func sampleAffine(bin []bool, w, h int, tl, tr, bl finderCandidate, dim int) []bool {
	span := float64(dim - 7)
	ux := (tr.x - tl.x) / span
	uy := (tr.y - tl.y) / span
	vx := (bl.x - tl.x) / span
	vy := (bl.y - tl.y) / span

	grid := make([]bool, dim*dim)
	for my := range dim {
		dy := float64(my) - 3.0
		for mx := range dim {
			dx := float64(mx) - 3.0
			px := int(math.Round(tl.x + dx*ux + dy*vx))
			py := int(math.Round(tl.y + dx*uy + dy*vy))
			if px >= 0 && py >= 0 && px < w && py < h {
				grid[my*dim+mx] = bin[py*w+px]
			}
		}
	}
	return grid
}

// RenderRGBA renders a QR Code into an RGBA pixel buffer (useful for tests
// and image round-tripping).
func (c *Code) RenderRGBA(scale, margin int, darkRGBA, lightRGBA [4]byte) (pixels []byte, width, height int) {
	if scale < 1 {
		scale = 4
	}
	if margin < 0 {
		margin = 4
	}
	total := c.Size + 2*margin
	width = total * scale
	height = total * scale
	pixels = make([]byte, width*height*4)
	for y := range height {
		my := y/scale - margin
		for x := range width {
			mx := x/scale - margin
			col := lightRGBA
			if c.At(mx, my) {
				col = darkRGBA
			}
			p := (y*width + x) * 4
			pixels[p] = col[0]
			pixels[p+1] = col[1]
			pixels[p+2] = col[2]
			pixels[p+3] = col[3]
		}
	}
	return pixels, width, height
}

// DescribePayload classifies a decoded QR string into a short human-readable type.
func DescribePayload(text string) string {
	upper := strings.ToUpper(text)
	switch {
	case strings.HasPrefix(upper, "HTTP://") || strings.HasPrefix(upper, "HTTPS://"):
		return "URL"
	case strings.HasPrefix(upper, "WIFI:"):
		return "Wi-Fi"
	case strings.HasPrefix(upper, "BEGIN:VCARD"):
		return "Contact (vCard)"
	case strings.HasPrefix(upper, "MAILTO:"):
		return "Email"
	default:
		return "Text"
	}
}
