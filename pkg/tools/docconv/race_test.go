//go:build race

package docconv

// The race detector makes reading many times slower; the time limits of the
// tests that guard against quadratic work grow with it.
const raceSlowdown = 10
