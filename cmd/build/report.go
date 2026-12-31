package main

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/FumingPower3925/libreutils/internal/site"
)

// size is how large a file is, as stored and as a browser downloads it.
type size struct {
	raw  int
	gzip int
}

// wasmBudget is the largest a WebAssembly module may be. A module is
// downloaded the first time its tool is used, so its size is how long that
// first use takes; the build fails rather than let it grow unnoticed.
var wasmBudget = size{raw: 5 << 20, gzip: 3 << 19}

// countingWriter counts the bytes written to it and keeps none.
type countingWriter struct{ n int }

func (w *countingWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	return len(p), nil
}

// gzipSize returns the size of data once compressed as well as gzip can.
func gzipSize(data []byte) int {
	var count countingWriter
	// The level is valid and the writer never fails, so nothing here can.
	zw, _ := gzip.NewWriterLevel(&count, gzip.BestCompression)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return count.n
}

// measure returns the size of every file, in the order of files.
func measure(files []site.File) []size {
	sizes := make([]size, len(files))
	var wg sync.WaitGroup
	for i, file := range files {
		wg.Go(func() {
			sizes[i] = size{raw: len(file.Data), gzip: gzipSize(file.Data)}
		})
	}
	wg.Wait()
	return sizes
}

// isModule reports whether a file of the site is a WebAssembly module.
func isModule(path string) bool {
	return strings.HasPrefix(path, "wasm/") && strings.HasSuffix(path, ".wasm")
}

// checkBudgets reports every WebAssembly module that is larger than limit.
func checkBudgets(files []site.File, sizes []size, limit size) error {
	var errs []error
	for i, file := range files {
		if !isModule(file.Path) {
			continue
		}
		if sizes[i].raw > limit.raw {
			errs = append(errs, fmt.Errorf("%s is %s, over the budget of %s for a WebAssembly module",
				file.Path, formatSize(sizes[i].raw), formatSize(limit.raw)))
		}
		if sizes[i].gzip > limit.gzip {
			errs = append(errs, fmt.Errorf("%s is %s compressed, over the budget of %s for a WebAssembly module",
				file.Path, formatSize(sizes[i].gzip), formatSize(limit.gzip)))
		}
	}
	return errors.Join(errs...)
}

// formatSize writes a number of bytes the way people read it.
func formatSize(n int) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%.2f MiB", float64(n)/(1<<20))
	}
}

// printReport lists every file of the site with its size.
func printReport(w io.Writer, files []site.File, sizes []size) {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w)
	fmt.Fprintln(table, "Size\tGzip\t File")
	var total size
	for i, file := range files {
		total.raw += sizes[i].raw
		total.gzip += sizes[i].gzip
		fmt.Fprintf(table, "%s\t%s\t %s\n", formatSize(sizes[i].raw), formatSize(sizes[i].gzip), file.Path)
	}
	fmt.Fprintf(table, "%s\t%s\t %d files\n", formatSize(total.raw), formatSize(total.gzip), len(files))
	table.Flush()
	fmt.Fprintf(w, "\nEvery WebAssembly module is within its budget of %s (%s compressed).\n",
		formatSize(wasmBudget.raw), formatSize(wasmBudget.gzip))
}
