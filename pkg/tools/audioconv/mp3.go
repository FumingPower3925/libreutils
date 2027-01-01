package audioconv

import (
	"errors"
	"math"
)

// The MP3 encoder writes MPEG-1 Layer III at constant bit rate: the 32 band
// polyphase filter bank and the 36 point MDCT of the standard (ISO/IEC 11172-3),
// the power-law quantiser with one global gain per granule, Huffman coding with
// the standard's tables, and plain frames with 0xFFFB headers. Blocks are
// always long, scale factors are zero and there is no bit reservoir, so it is
// a baseline encoder: correct and decodable by every player, and simple.

// MP3 encoder errors.
var (
	ErrMP3Rate    = errors.New("MP3 needs a sample rate of 32, 44.1 or 48 kHz")
	ErrMP3Bitrate = errors.New("MP3 needs a bit rate of 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256 or 320 kbps")
)

// MP3Bitrates lists the bit rates of MPEG-1 Layer III, in kbps.
var MP3Bitrates = []int{32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}

// MP3SampleRates lists the sample rates of MPEG-1, in Hz, in the order of the
// two bit field of the frame header.
var MP3SampleRates = []int{44100, 48000, 32000}

const (
	mp3GranuleSize = 576
	mp3FrameSize   = 1152
	// mp3EncoderDelay is how many samples the filter bank and MDCT delay the
	// signal, as written in the Xing header so that players cut it off.
	mp3EncoderDelay = 528
	// mp3DecoderDelay is the delay of every standard decoder.
	mp3DecoderDelay = 529
	mp3MaxIx        = 8206 // 15 + 2^13 - 1, the largest value the tables can carry
)

// sfbLong holds the scale factor band edges of long blocks for 44.1, 48 and 32 kHz.
var sfbLong = [3][23]int{
	{0, 4, 8, 12, 16, 20, 24, 30, 36, 44, 52, 62, 74, 90, 110, 134, 162, 196, 238, 288, 342, 418, 576},
	{0, 4, 8, 12, 16, 20, 24, 30, 36, 42, 50, 60, 72, 88, 106, 128, 156, 190, 230, 276, 330, 384, 576},
	{0, 4, 8, 12, 16, 20, 24, 30, 36, 44, 54, 66, 82, 102, 126, 156, 194, 240, 296, 364, 448, 550, 576},
}

var (
	mp3Window  [512]float64
	mp3Matrix  [32 * 64]float64
	mp3Cos72   [144]float64
	mp3MDCTWin [36]float64
	mp3CS      [8]float64
	mp3CA      [8]float64
	mp3Gain    [256]float64
	mp3Pow16   [16]float64
)

func init() {
	for i := 0; i <= 256; i++ {
		v := float64(enWindowHalf[i]) / 2097152
		mp3Window[i] = v
		if i != 0 {
			if i&63 != 0 {
				v = -v
			}
			mp3Window[512-i] = v
		}
	}
	cos64 := [128]float64{}
	for m := range cos64 {
		cos64[m] = detCos(float64(m) * (math.Pi / 64))
	}
	for k := range 32 {
		for i := range 64 {
			m := (2*k + 1) * (i - 16)
			if m < 0 {
				m = -m
			}
			mp3Matrix[k*64+i] = cos64[m%128]
		}
	}
	for m := range mp3Cos72 {
		mp3Cos72[m] = detCos(float64(m) * (math.Pi / 72))
	}
	for i := range mp3MDCTWin {
		// The window is half a sine wave; its values are the cosines of odd
		// multiples of a 72nd of a half turn, which the table holds.
		m := 35 - 2*i
		if m < 0 {
			m = -m
		}
		mp3MDCTWin[i] = mp3Cos72[m]
	}
	for i, c := range [8]float64{-0.6, -0.535, -0.33, -0.185, -0.095, -0.041, -0.0142, -0.0037} {
		d := math.Sqrt(1 + float64(c*c))
		mp3CS[i], mp3CA[i] = 1/d, c/d
	}
	base := math.Sqrt(math.Sqrt(math.Sqrt(math.Sqrt(2))))
	mp3Pow16[0] = 1
	for j := 1; j < 16; j++ {
		mp3Pow16[j] = float64(mp3Pow16[j-1] * base)
	}
	for g := range mp3Gain {
		e := -3 * (g - 210)
		mp3Gain[g] = float64(pow2(e>>4) * mp3Pow16[e&15])
	}
}

// mp3FrameBytes returns the size of a frame in bytes.
func mp3FrameBytes(kbps, rate, padding int) int {
	return 144*kbps*1000/rate + padding
}

// MP3Encoder turns 1152 samples per channel at a time into MP3 frames.
type MP3Encoder struct {
	rate, channels, kbps int
	rateIdx, bitrateIdx  int
	sfb                  *[23]int
	x                    [2][512]float64
	prev                 [2][32][18]float64
	acc                  int
	// hook, when set, is called with every planned granule; tests use it.
	hook func(gr, ch int, g *mp3Granule)
}

// NewMP3Encoder starts an encoder for the given format.
func NewMP3Encoder(rate, channels, kbps int) (*MP3Encoder, error) {
	e := &MP3Encoder{rate: rate, channels: channels, kbps: kbps, rateIdx: -1, bitrateIdx: -1}
	for i, r := range MP3SampleRates {
		if r == rate {
			e.rateIdx = i
		}
	}
	for i, b := range MP3Bitrates {
		if b == kbps {
			e.bitrateIdx = i + 1
		}
	}
	if e.rateIdx < 0 {
		return nil, ErrMP3Rate
	}
	if e.bitrateIdx < 0 {
		return nil, ErrMP3Bitrate
	}
	if channels != 1 && channels != 2 {
		return nil, ErrBadChannels
	}
	e.sfb = &sfbLong[e.rateIdx]
	return e, nil
}

// analyze feeds 32 samples to the polyphase filter bank of a channel.
func (e *MP3Encoder) analyze(ch int, in []float32, out *[32]float64) {
	x := &e.x[ch]
	copy(x[32:], x[:480])
	for i := range 32 {
		x[31-i] = float64(in[i])
	}
	var y [64]float64
	for i := range 64 {
		sum := 0.0
		for j := range 8 {
			sum += float64(mp3Window[i+64*j] * x[i+64*j])
		}
		y[i] = sum
	}
	for k := range 32 {
		sum := 0.0
		row := mp3Matrix[k*64 : k*64+64]
		for i := range 64 {
			sum += float64(row[i] * y[i])
		}
		out[k] = sum
	}
}

// mdctScale makes the decoder's unnormalised inverse transform give back what went in.
const mdctScale = 1.0 / 9

// granuleSpectrum turns 576 samples of a channel into 576 spectral lines.
func (e *MP3Encoder) granuleSpectrum(ch int, in []float32, xr *[576]float64) {
	var sub [18][32]float64
	for slot := range 18 {
		e.analyze(ch, in[slot*32:slot*32+32], &sub[slot])
	}
	// Every odd sample of every odd band is turned over.
	for slot := 1; slot < 18; slot += 2 {
		for sb := 1; sb < 32; sb += 2 {
			sub[slot][sb] = -sub[slot][sb]
		}
	}
	for sb := range 32 {
		var z [36]float64
		for i := range 18 {
			z[i] = float64(mp3MDCTWin[i] * e.prev[ch][sb][i])
			z[18+i] = float64(mp3MDCTWin[18+i] * sub[i][sb])
		}
		for k := range 18 {
			sum := 0.0
			for i := range 36 {
				sum += float64(z[i] * mp3Cos72[((2*i+19)*(2*k+1))%144])
			}
			xr[sb*18+k] = float64(sum * mdctScale)
		}
		for i := range 18 {
			e.prev[ch][sb][i] = sub[i][sb]
		}
	}
	// Butterflies between neighbouring bands, against aliasing.
	for sb := 1; sb < 32; sb++ {
		for i := range 8 {
			up, down := xr[sb*18-1-i], xr[sb*18+i]
			xr[sb*18-1-i] = float64(up*mp3CS[i]) + float64(down*mp3CA[i])
			xr[sb*18+i] = float64(down*mp3CS[i]) - float64(up*mp3CA[i])
		}
	}
}

// mp3Granule is a planned granule of one channel.
type mp3Granule struct {
	ix          [576]int32
	neg         [576]bool
	gain        int
	bigValues   int // in pairs
	count1      int // in quadruples
	region0     int
	region1     int
	tables      [3]int
	count1Table int
	bits        int
}

const costInf = 1 << 24

// bestTables lists the tables that are tried for a region, with the largest
// value each can carry without an escape (or, past 15, with its linbits).
var bestTables = func() []int {
	t := []int{1, 2, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 15}
	for i := 16; i < 32; i++ {
		t = append(t, i)
	}
	return t
}()

func tableLimit(t int) int {
	h := &huffTables[t]
	if h.linbits > 0 {
		return 15 + 1<<uint(h.linbits) - 1
	}
	return h.xlen - 1
}

// pairCost is the bits of coding a pair of magnitudes with a table, or costInf.
func pairCost(t, x, y int) int {
	h := &huffTables[t]
	if h.linbits == 0 {
		if x >= h.xlen || y >= h.xlen {
			return costInf
		}
		c := int(h.lens[x*h.xlen+y])
		if x != 0 {
			c++
		}
		if y != 0 {
			c++
		}
		return c
	}
	c := 0
	if x > 14 {
		x, c = 15, c+h.linbits
	}
	if y > 14 {
		y, c = 15, c+h.linbits
	}
	c += int(h.lens[x*16+y])
	if x != 0 {
		c++
	}
	if y != 0 {
		c++
	}
	return c
}

// plan chooses the Huffman coding of the quantised values: the split into big
// values, count1 and zeros, the regions and their tables.
func (e *MP3Encoder) plan(g *mp3Granule) {
	ix := &g.ix
	end := 576
	for end > 0 && ix[end-1] == 0 {
		end--
	}
	k := end
	for k > 0 && ix[k-1] <= 1 {
		k--
	}
	bv2 := (k + 1) &^ 1
	n1 := 0
	if end > bv2 {
		n1 = (end - bv2 + 3) / 4
	}
	if bv2+4*n1 > 576 {
		bv2 += 2
		n1 = 0
		if end > bv2 {
			n1 = (end - bv2 + 3) / 4
		}
	}
	g.bigValues, g.count1 = bv2/2, n1
	g.tables, g.region0, g.region1, g.bits = [3]int{}, 0, 0, 0

	sfb := e.sfb
	var bandMax [22]int
	globalMax := 0
	for b := range 22 {
		for i := sfb[b]; i < min(sfb[b+1], bv2); i++ {
			bandMax[b] = max(bandMax[b], int(ix[i]))
		}
		globalMax = max(globalMax, bandMax[b])
	}
	var prefix [32][23]int
	candidates := bestTables
	if globalMax <= 15 {
		candidates = bestTables[:13]
	}
	for _, t := range candidates {
		limit := tableLimit(t)
		for b := range 22 {
			c := 0
			if bandMax[b] > limit {
				c = costInf
			} else {
				for i := sfb[b]; i < min(sfb[b+1], bv2); i += 2 {
					c += pairCost(t, int(ix[i]), int(ix[i+1]))
				}
			}
			prefix[t][b+1] = prefix[t][b] + c
		}
	}
	regionCost := func(from, to int) (int, int) {
		zero := true
		for b := from; b < to; b++ {
			if bandMax[b] != 0 {
				zero = false
			}
		}
		if zero {
			return 0, 0
		}
		best, table := costInf, 0
		for _, t := range candidates {
			if c := prefix[t][to] - prefix[t][from]; c < best {
				best, table = c, t
			}
		}
		return best, table
	}
	bestBits := -1
	if bv2 == 0 {
		bestBits = 0
	}
	for r0 := 0; r0 < 16 && bestBits != 0; r0++ {
		for r1 := range 8 {
			b1, b2 := r0+1, r0+r1+2
			if b2 > 22 {
				break
			}
			c0, t0 := regionCost(0, b1)
			c1, t1 := regionCost(b1, b2)
			c2, t2 := regionCost(b2, 22)
			if total := c0 + c1 + c2; total < costInf && (bestBits < 0 || total < bestBits) {
				bestBits = total
				g.region0, g.region1, g.tables = r0, r1, [3]int{t0, t1, t2}
			}
		}
	}
	if bestBits < 0 {
		g.bits = costInf
		return
	}
	bits := bestBits
	// The count1 region, with table A or B.
	costA, costB := 0, 0
	for i := bv2; i < bv2+4*n1; i += 4 {
		idx := int(ix[i]) + int(ix[i+1])<<1 + int(ix[i+2])<<2 + int(ix[i+3])<<3
		signs := 0
		for j := range 4 {
			if ix[i+j] != 0 {
				signs++
			}
		}
		costA += int(huffTables[32].lens[idx]) + signs
		costB += 4 + signs
	}
	if costB < costA {
		g.count1Table = 1
		bits += costB
	} else {
		g.count1Table = 0
		bits += costA
	}
	g.bits = bits
}

// quantize fills the granule's values for a global gain and reports the
// largest, or false if one does not fit.
func quantize(a *[576]float64, gain int, ix *[576]int32) bool {
	f := mp3Gain[gain]
	for i := range a {
		v := math.Floor(float64(a[i]*f) + 0.4054)
		if v > mp3MaxIx {
			return false
		}
		ix[i] = int32(v)
	}
	return true
}

// encodeGranule finds the finest quantiser whose Huffman coding fits the budget.
func (e *MP3Encoder) encodeGranule(xr *[576]float64, budget int, g *mp3Granule) {
	var a [576]float64
	for i, v := range xr {
		g.neg[i] = v < 0
		s := math.Sqrt(math.Abs(v))
		a[i] = float64(s * math.Sqrt(s))
	}
	fits := func(gain int) bool {
		if !quantize(&a, gain, &g.ix) {
			return false
		}
		e.plan(g)
		return g.bits <= budget
	}
	lo, hi := 0, 255
	for lo < hi {
		mid := (lo + hi) >> 1
		if fits(mid) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	fits(lo)
	g.gain = lo
}

func (e *MP3Encoder) writeGranule(w *bitWriter, g *mp3Granule) {
	ix := &g.ix
	put := func(from, to, t int) {
		h := &huffTables[t]
		for i := from; i < to; i += 2 {
			x, y := int(ix[i]), int(ix[i+1])
			if h.linbits == 0 {
				idx := x*h.xlen + y
				w.put(uint64(h.codes[idx]), int(h.lens[idx]))
				if x != 0 {
					w.put(b2u(g.neg[i]), 1)
				}
				if y != 0 {
					w.put(b2u(g.neg[i+1]), 1)
				}
				continue
			}
			ex, ey := min(x, 15), min(y, 15)
			idx := ex*16 + ey
			w.put(uint64(h.codes[idx]), int(h.lens[idx]))
			if x > 14 {
				w.put(uint64(x-15), h.linbits)
			}
			if x != 0 {
				w.put(b2u(g.neg[i]), 1)
			}
			if y > 14 {
				w.put(uint64(y-15), h.linbits)
			}
			if y != 0 {
				w.put(b2u(g.neg[i+1]), 1)
			}
		}
	}
	bv2 := g.bigValues * 2
	start1 := min(e.sfb[g.region0+1], bv2)
	start2 := min(e.sfb[g.region0+g.region1+2], bv2)
	if g.tables[0] != 0 {
		put(0, start1, g.tables[0])
	}
	if g.tables[1] != 0 {
		put(start1, start2, g.tables[1])
	}
	if g.tables[2] != 0 {
		put(start2, bv2, g.tables[2])
	}
	h := &huffTables[32+g.count1Table]
	for i := bv2; i < bv2+4*g.count1; i += 4 {
		idx := int(ix[i]) + int(ix[i+1])<<1 + int(ix[i+2])<<2 + int(ix[i+3])<<3
		w.put(uint64(h.codes[idx]), int(h.lens[idx]))
		for j := range 4 {
			if ix[i+j] != 0 {
				w.put(b2u(g.neg[i+j]), 1)
			}
		}
	}
}

func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// EncodeFrame encodes the next 1152 samples of every channel into one frame.
func (e *MP3Encoder) EncodeFrame(pcm [][]float32) []byte {
	padding := 0
	e.acc += 144 * e.kbps * 1000 % e.rate
	if e.acc >= e.rate {
		e.acc -= e.rate
		padding = 1
	}
	frameBytes := mp3FrameBytes(e.kbps, e.rate, padding)
	sideBytes := 32
	if e.channels == 1 {
		sideBytes = 17
	}
	mainBits := (frameBytes - 4 - sideBytes) * 8

	var grs [2][2]mp3Granule
	slots := 2 * e.channels
	remaining := mainBits
	for gr := range 2 {
		for ch := range e.channels {
			var xr [576]float64
			e.granuleSpectrum(ch, pcm[ch][gr*576:gr*576+576], &xr)
			budget := min(remaining/slots, 4095)
			e.encodeGranule(&xr, budget, &grs[gr][ch])
			remaining -= grs[gr][ch].bits
			if e.hook != nil {
				e.hook(gr, ch, &grs[gr][ch])
			}
			slots--
		}
	}

	w := &bitWriter{buf: make([]byte, 0, frameBytes)}
	mp3Header(w, e.bitrateIdx, e.rateIdx, padding, e.channels)
	w.put(0, 9) // main_data_begin: the data starts right after the side information
	if e.channels == 1 {
		w.put(0, 5)
	} else {
		w.put(0, 3)
	}
	w.put(0, 4*e.channels) // scfsi
	for gr := range 2 {
		for ch := range e.channels {
			g := &grs[gr][ch]
			w.put(uint64(g.bits), 12)
			w.put(uint64(g.bigValues), 9)
			w.put(uint64(g.gain), 8)
			w.put(0, 4) // scalefac_compress
			w.put(0, 1) // window_switching_flag
			for _, t := range g.tables {
				w.put(uint64(t), 5)
			}
			w.put(uint64(g.region0), 4)
			w.put(uint64(g.region1), 3)
			w.put(0, 1) // preflag
			w.put(0, 1) // scalefac_scale
			w.put(uint64(g.count1Table), 1)
		}
	}
	for gr := range 2 {
		for ch := range e.channels {
			e.writeGranule(w, &grs[gr][ch])
		}
	}
	w.align()
	for len(w.buf) < frameBytes {
		w.buf = append(w.buf, 0)
	}
	return w.buf
}

func mp3Header(w *bitWriter, bitrateIdx, rateIdx, padding, channels int) {
	w.put(0xfffb, 16) // sync, MPEG-1, Layer III, no CRC
	w.put(uint64(bitrateIdx), 4)
	w.put(uint64(rateIdx), 2)
	w.put(uint64(padding), 1)
	w.put(0, 1) // private
	if channels == 1 {
		w.put(3, 2) // single channel
	} else {
		w.put(0, 2) // stereo
	}
	w.put(0, 2) // mode extension
	w.put(0, 1) // copyright
	w.put(1, 1) // original
	w.put(0, 2) // emphasis
}

func crc16ARC(b []byte) uint16 {
	var crc uint16
	for _, v := range b {
		crc ^= uint16(v)
		for range 8 {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0xa001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// mp3InfoFrame builds the first frame of a file: silence that carries an
// "Info" header with the number of frames and bytes and the delay and padding,
// so that players play exactly the audio that was encoded.
func mp3InfoFrame(kbps, rate, channels, audioFrames, audioBytes, samples int) []byte {
	rateIdx, bitrateIdx := 0, 0
	for i, r := range MP3SampleRates {
		if r == rate {
			rateIdx = i
		}
	}
	for i, b := range MP3Bitrates {
		if b == kbps {
			bitrateIdx = i + 1
		}
	}
	size := mp3FrameBytes(kbps, rate, 0)
	sideBytes := 32
	if channels == 1 {
		sideBytes = 17
	}
	const tagBytes = 4 + 4 + 4 + 4 + 100 + 4 + 36
	if size < 4+sideBytes+tagBytes {
		return nil
	}
	w := &bitWriter{}
	mp3Header(w, bitrateIdx, rateIdx, 0, channels)
	w.zeros(sideBytes * 8)
	for _, c := range []byte("Info") {
		w.put(uint64(c), 8)
	}
	w.put(0xf, 32) // frames, bytes, table of contents and quality are present
	w.put(uint64(audioFrames), 32)
	w.put(uint64(size+audioBytes), 32)
	for i := range 100 {
		w.put(uint64(i*256/100), 8)
	}
	w.put(0, 32) // quality
	for _, c := range []byte("LAME-LU01") {
		w.put(uint64(c), 8)
	}
	w.put(1, 8) // tag revision 0, constant bit rate
	w.put(0, 8) // low pass filter: none
	w.zeros(64) // replay gain
	w.put(0, 8)
	w.put(uint64(min(kbps, 255)), 8)
	padding := audioFrames*mp3FrameSize - mp3EncoderDelay - samples
	w.put(uint64(mp3EncoderDelay)<<12|uint64(padding), 24)
	w.put(0, 8)
	w.put(0, 8)
	w.put(0, 16)
	w.put(uint64(size+audioBytes), 32)
	w.put(0, 16) // music CRC, set by the caller once it has the music
	w.put(0, 16) // tag CRC
	for len(w.buf) < size {
		w.buf = append(w.buf, 0)
	}
	return w.buf
}

// MP3Frames returns how many frames EncodeMP3 writes after the Info frame
// for a number of samples.
func MP3Frames(samples int) int {
	return (samples + mp3EncoderDelay + mp3DecoderDelay + mp3FrameSize - 1) / mp3FrameSize
}

// EncodeMP3 writes an MP3 file of 1 or 2 channels at constant bit rate.
func EncodeMP3(ch [][]float32, rate, kbps int) ([]byte, error) {
	n, err := frames(ch)
	if err != nil {
		return nil, err
	}
	enc, err := NewMP3Encoder(rate, len(ch), kbps)
	if err != nil {
		return nil, err
	}
	total := MP3Frames(n)
	var music []byte
	block := make([][]float32, len(ch))
	for c := range block {
		block[c] = make([]float32, mp3FrameSize)
	}
	for f := range total {
		for c := range ch {
			clear(block[c])
			if lo := f * mp3FrameSize; lo < n {
				copy(block[c], ch[c][lo:min(lo+mp3FrameSize, n)])
			}
		}
		music = append(music, enc.EncodeFrame(block)...)
	}
	info := mp3InfoFrame(kbps, rate, len(ch), total, len(music), n)
	if info == nil {
		return music, nil
	}
	sideBytes := 32
	if len(ch) == 1 {
		sideBytes = 17
	}
	crcAt := 4 + sideBytes + 4 + 4 + 4 + 4 + 100 + 4 + 36 - 4
	music16 := crc16ARC(music)
	info[crcAt] = byte(music16 >> 8)
	info[crcAt+1] = byte(music16)
	tag16 := crc16ARC(info[:crcAt+2])
	info[crcAt+2] = byte(tag16 >> 8)
	info[crcAt+3] = byte(tag16)
	return append(info, music...), nil
}

// MP3Table describes table t of Layer III Huffman coding, for tests that hold
// the browser script's copy of the tables to this one.
func MP3Table(t int) (xlen, linbits int, codes []uint16, lens []uint8, ok bool) {
	if t < 0 || t >= len(huffTables) || huffTables[t].codes == nil {
		return 0, 0, nil, nil, false
	}
	h := &huffTables[t]
	return h.xlen, h.linbits, h.codes, h.lens, true
}

// MP3WindowHalf returns the first 257 coefficients of the analysis window, times 2^21.
func MP3WindowHalf() []int32 {
	return enWindowHalf[:]
}
