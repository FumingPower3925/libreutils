//go:build race

package spreadsheetconverter

// The race detector makes parsing several times slower; the time limits of the
// tests that guard against quadratic work grow with it.
const raceSlowdown = 5
