package audioconv

import (
	"crypto/md5" //nolint:gosec // FLAC stores an MD5 of the audio; it is a checksum here, not security.
	"errors"
)

// FLACBlockSize is the number of samples in every FLAC frame but the last.
const FLACBlockSize = 4096

var flacRateCodes = map[int]int{88200: 1, 176400: 2, 192000: 3, 8000: 4, 16000: 5, 22050: 6, 24000: 7, 32000: 8, 44100: 9, 48000: 10, 96000: 11}

// utf8Number writes a frame number the way FLAC does: as a UTF-8 sequence
// that is allowed to be up to six bytes long.
func utf8Number(w *bitWriter, n int) {
	if n < 0x80 {
		w.put(uint64(n), 8)
		return
	}
	count := 2
	for lim := 0x800; n >= lim && count < 6; lim <<= 5 {
		count++
	}
	prefix := [...]int{0, 0, 0xc0, 0xe0, 0xf0, 0xf8, 0xfc}[count]
	w.put(uint64(prefix|n>>(6*(count-1))), 8)
	for i := count - 2; i >= 0; i-- {
		w.put(uint64(0x80|n>>(6*i)&0x3f), 8)
	}
}

// subframe is an encoded channel of one frame.
type subframe struct {
	bits int
	w    bitWriter
}

// riceCost returns the total bits of coding values (already zigzagged) in
// partitions of the given order and the parameter of each.
func ricePartitions(u []uint32, n, order, partOrder int) (bits int, params []int) {
	parts := 1 << partOrder
	size := n >> partOrder
	params = make([]int, parts)
	pos := 0
	bits = 0
	for p := range parts {
		count := size
		if p == 0 {
			count -= order
		}
		var sum uint64
		for _, v := range u[pos : pos+count] {
			sum += uint64(v)
		}
		k := 0
		if count > 0 {
			k = bitLen(uint32(sum/uint64(count))) - 1 //nolint:gosec // the mean of uint32 values fits
			k = min(max(k, 0), 30)
		}
		bits += count * (k + 1)
		for _, v := range u[pos : pos+count] {
			bits += int(v >> uint(k))
		}
		params[p] = k
		pos += count
	}
	return bits, params
}

func zigzag(e int64) uint32 {
	if e >= 0 {
		return uint32(e << 1) //nolint:gosec // residuals are far below 2^31
	}
	return uint32((-e << 1) - 1) //nolint:gosec // see above
}

// fixedResidual computes the residual of the fixed predictor of the given order.
func fixedResidual(x []int32, order int) []int64 {
	e := make([]int64, len(x)-order)
	for i := order; i < len(x); i++ {
		v := int64(x[i])
		switch order {
		case 1:
			v -= int64(x[i-1])
		case 2:
			v -= 2*int64(x[i-1]) - int64(x[i-2])
		case 3:
			v -= 3*int64(x[i-1]) - 3*int64(x[i-2]) + int64(x[i-3])
		case 4:
			v -= 4*int64(x[i-1]) - 6*int64(x[i-2]) + 4*int64(x[i-3]) - int64(x[i-4])
		}
		e[i-order] = v
	}
	return e
}

// encodeSubframe codes the samples of one channel with the cheapest of
// constant, fixed predictor and verbatim.
func encodeSubframe(x []int32, bps int) *subframe {
	n := len(x)
	s := &subframe{}
	w := &s.w
	constant := true
	for _, v := range x {
		if v != x[0] {
			constant = false
			break
		}
	}
	if constant {
		w.put(0, 8)
		w.put(uint64(uint32(x[0])), bps)
		s.bits = 8 + bps
		return s
	}
	verbatimBits := 8 + n*bps

	// The order with the smallest sum of residuals wins, as in libFLAC.
	best, bestSum := -1, uint64(0)
	var bestRes []int64
	for order := 0; order <= 4 && order < n; order++ {
		e := fixedResidual(x, order)
		var sum uint64
		for _, v := range e {
			if v < 0 {
				v = -v
			}
			sum += uint64(v)
		}
		if best < 0 || sum < bestSum {
			best, bestSum, bestRes = order, sum, e
		}
	}
	order := best
	u := make([]uint32, len(bestRes))
	for i, v := range bestRes {
		u[i] = zigzag(v)
	}
	// Choose the partition order with the fewest bits.
	bestBits, bestPart := -1, 0
	var bestParams []int
	for p := 0; p <= 8; p++ {
		if n%(1<<p) != 0 || n>>p <= order {
			break
		}
		bits, params := ricePartitions(u, n, order, p)
		if bestBits < 0 || bits < bestBits {
			bestBits, bestPart, bestParams = bits, p, params
		}
	}
	maxK := 0
	for _, k := range bestParams {
		maxK = max(maxK, k)
	}
	method, paramBits := 0, 4
	if maxK > 14 {
		method, paramBits = 1, 5
	}
	fixedBits := 8 + order*bps + 2 + 4 + len(bestParams)*paramBits + bestBits
	if bestBits < 0 || fixedBits >= verbatimBits {
		w.put(1<<1, 8)
		for _, v := range x {
			w.put(uint64(uint32(v)), bps)
		}
		s.bits = verbatimBits
		return s
	}
	w.put(uint64(8+order)<<1, 8)
	for _, v := range x[:order] {
		w.put(uint64(uint32(v)), bps)
	}
	w.put(uint64(method), 2)
	w.put(uint64(bestPart), 4)
	pos := 0
	size := n >> bestPart
	for p, k := range bestParams {
		w.put(uint64(k), paramBits)
		count := size
		if p == 0 {
			count -= order
		}
		for _, v := range u[pos : pos+count] {
			q := int(v >> uint(k))
			w.zeros(q)
			w.put(1, 1)
			w.put(uint64(v)&(1<<uint(k)-1), k)
		}
		pos += count
	}
	s.bits = fixedBits
	return s
}

// EncodeFLAC writes lossless FLAC of 16 or 24 bit audio: fixed predictors of
// order 0 to 4 with Rice coding, constant and verbatim subframes, and the
// best of the four stereo modes for every frame.
func EncodeFLAC(ch [][]float32, rate, bits int) ([]byte, error) {
	n, err := frames(ch)
	if err != nil {
		return nil, err
	}
	if len(ch) > MaxChannels {
		return nil, ErrBadChannels
	}
	if rate < MinSampleRate || rate > MaxSampleRate {
		return nil, ErrBadRate
	}
	if bits != 16 && bits != 24 {
		return nil, errors.New("the bit depth must be 16 or 24")
	}
	ints := make([][]int32, len(ch))
	for c := range ch {
		ints[c] = make([]int32, n)
		for i, v := range ch[c] {
			ints[c][i] = Quantize(v, bits)
		}
	}
	sum := md5.New() //nolint:gosec // see the import
	chunk := make([]byte, 0, FLACBlockSize*len(ch)*3)
	for start := 0; start < n; start += FLACBlockSize {
		chunk = chunk[:0]
		for i := start; i < min(start+FLACBlockSize, n); i++ {
			for c := range ch {
				v := uint32(ints[c][i])
				chunk = append(chunk, byte(v), byte(v>>8))
				if bits == 24 {
					chunk = append(chunk, byte(v>>16))
				}
			}
		}
		sum.Write(chunk)
	}

	var frameBytes [][]byte
	minFrame, maxFrame := 0, 0
	for start, index := 0, 0; start < n; start, index = start+FLACBlockSize, index+1 {
		end := min(start+FLACBlockSize, n)
		f := encodeFLACFrame(ints, start, end, index, rate, bits)
		if minFrame == 0 || len(f) < minFrame {
			minFrame = len(f)
		}
		maxFrame = max(maxFrame, len(f))
		frameBytes = append(frameBytes, f)
	}
	minBlock := FLACBlockSize
	if n < FLACBlockSize {
		minBlock = max(n, 16)
	}
	w := &bitWriter{}
	for _, b := range []byte("fLaC") {
		w.put(uint64(b), 8)
	}
	w.put(0x80, 8) // the last metadata block, of type STREAMINFO
	w.put(34, 24)
	w.put(uint64(minBlock), 16)
	w.put(uint64(minBlock), 16)
	w.put(uint64(minFrame), 24)
	w.put(uint64(maxFrame), 24)
	w.put(uint64(rate), 20)
	w.put(uint64(len(ch)-1), 3)
	w.put(uint64(bits-1), 5)
	w.put(uint64(n), 36)
	out := w.buf
	out = sum.Sum(out)
	for _, f := range frameBytes {
		out = append(out, f...)
	}
	return out, nil
}

func encodeFLACFrame(ints [][]int32, start, end, index, rate, bps int) []byte {
	size := end - start
	w := &bitWriter{}
	w.put(0xfff8, 16)
	switch {
	case size == FLACBlockSize:
		w.put(0xc, 4)
	case size <= 256:
		w.put(6, 4)
	default:
		w.put(7, 4)
	}
	w.put(uint64(flacRateCodes[rate]), 4)
	left := ints[0][start:end]
	var subs []*subframe
	assignment := len(ints) - 1
	if len(ints) == 2 {
		right := ints[1][start:end]
		side := make([]int32, size)
		mid := make([]int32, size)
		for i := range size {
			side[i] = left[i] - right[i]
			mid[i] = int32((int64(left[i]) + int64(right[i])) >> 1)
		}
		l, r := encodeSubframe(left, bps), encodeSubframe(right, bps)
		s, m := encodeSubframe(side, bps+1), encodeSubframe(mid, bps)
		// Independent, left/side, side/right, mid/side; the first wins ties.
		options := []struct{ bits, code int }{{l.bits + r.bits, assignment}, {l.bits + s.bits, 8}, {s.bits + r.bits, 9}, {m.bits + s.bits, 10}}
		pick := options[0]
		for _, o := range options[1:] {
			if o.bits < pick.bits {
				pick = o
			}
		}
		assignment = pick.code
		switch pick.code {
		case 8:
			subs = []*subframe{l, s}
		case 9:
			subs = []*subframe{s, r}
		case 10:
			subs = []*subframe{m, s}
		default:
			subs = []*subframe{l, r}
		}
	} else {
		subs = []*subframe{encodeSubframe(left, bps)}
	}
	w.put(uint64(assignment), 4)
	if bps == 24 {
		w.put(6, 3)
	} else {
		w.put(4, 3)
	}
	w.put(0, 1)
	utf8Number(w, index)
	if size != FLACBlockSize {
		if size <= 256 {
			w.put(uint64(size-1), 8)
		} else {
			w.put(uint64(size-1), 16)
		}
	}
	w.align()
	w.put(uint64(crc8(w.buf)), 8)
	for _, s := range subs {
		// A subframe is not a whole number of bytes, so it is copied bit by bit.
		for _, b := range s.w.buf {
			w.put(uint64(b), 8)
		}
		if s.w.nbits > 0 {
			w.put(s.w.cur, int(s.w.nbits))
		}
	}
	w.align()
	crc := crc16(w.buf)
	w.put(uint64(crc), 16)
	return w.buf
}
