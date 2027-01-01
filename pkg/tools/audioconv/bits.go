package audioconv

// bitWriter collects bits, most significant first.
type bitWriter struct {
	buf   []byte
	cur   uint64
	nbits uint
}

// put writes the low n bits of v, n at most 32.
func (w *bitWriter) put(v uint64, n int) {
	if n == 0 {
		return
	}
	w.cur = w.cur<<uint(n) | v&(1<<uint(n)-1)
	w.nbits += uint(n)
	for w.nbits >= 8 {
		w.nbits -= 8
		w.buf = append(w.buf, byte(w.cur>>w.nbits))
	}
	w.cur &= 1<<w.nbits - 1
}

// zeros writes n zero bits.
func (w *bitWriter) zeros(n int) {
	for ; n > 16; n -= 16 {
		w.put(0, 16)
	}
	w.put(0, n)
}

// align pads with zero bits to a whole byte.
func (w *bitWriter) align() {
	if w.nbits != 0 {
		w.put(0, int(8-w.nbits))
	}
}

// bitLen is the number of bits the value needs, 0 for 0.
func bitLen(v uint32) int {
	n := 0
	for ; v != 0; v >>= 1 {
		n++
	}
	return n
}

// crc8 is the CRC of FLAC frame headers: polynomial 0x07, start value 0.
func crc8(b []byte) byte {
	var crc byte
	for _, v := range b {
		crc ^= v
		for range 8 {
			if crc&0x80 != 0 {
				crc = crc<<1 ^ 0x07
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// crc16 is the CRC of FLAC frames: polynomial 0x8005, start value 0.
func crc16(b []byte) uint16 {
	var crc uint16
	for _, v := range b {
		crc ^= uint16(v) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x8005
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
