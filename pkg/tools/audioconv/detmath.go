package audioconv

import "math"

const halfPi = math.Pi / 2

// sinSmall and cosSmall are the Taylor series of sine and cosine for an
// argument of at most a quarter of pi, written as nested products so that the
// order of every operation is fixed.
func sinSmall(r float64) float64 {
	r2 := float64(r * r)
	t := 1.0
	for n := 14; n >= 1; n-- {
		t = 1 - float64(float64(r2/float64((2*n)*(2*n+1)))*t)
	}
	return float64(r * t)
}

func cosSmall(r float64) float64 {
	r2 := float64(r * r)
	t := 1.0
	for n := 14; n >= 1; n-- {
		t = 1 - float64(float64(r2/float64((2*n-1)*(2*n)))*t)
	}
	return t
}

// reduce splits x into a whole number of quarter turns and a remainder.
func reduce(x float64) (quadrant int, r float64) {
	k := math.Floor(x/halfPi + 0.5)
	return int(int64(k) & 3), x - float64(k*halfPi)
}

// detSin is the sine of x, computed from the series above.
func detSin(x float64) float64 {
	q, r := reduce(x)
	switch q {
	case 0:
		return sinSmall(r)
	case 1:
		return cosSmall(r)
	case 2:
		return -sinSmall(r)
	}
	return -cosSmall(r)
}

// detCos is the cosine of x.
func detCos(x float64) float64 {
	q, r := reduce(x)
	switch q {
	case 0:
		return cosSmall(r)
	case 1:
		return -sinSmall(r)
	case 2:
		return -cosSmall(r)
	}
	return sinSmall(r)
}

// pow2 returns 2 to an integer power, exactly.
func pow2(e int) float64 {
	v := 1.0
	for ; e > 0; e-- {
		v *= 2
	}
	for ; e < 0; e++ {
		v /= 2
	}
	return v
}
