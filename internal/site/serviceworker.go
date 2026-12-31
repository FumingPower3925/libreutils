package site

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The two values the build writes into the service worker template.
const (
	swVersionPlaceholder  = "__LU_VERSION__"
	swPrecachePlaceholder = "__LU_PRECACHE__"
)

// notPrecached lists the files a visitor's browser never needs offline.
var notPrecached = []string{"_headers", "robots.txt", "sitemap.xml", "og-image.png"}

// addServiceWorker writes sw.js. It runs once, after every other file
// exists, because the worker carries the list of all of them and a version
// derived from their content.
func (gen *generator) addServiceWorker() error {
	return gen.stampServiceWorker(string(mustRead("assets/sw.tmpl.js")))
}

func (gen *generator) stampServiceWorker(template string) error {
	for _, placeholder := range []string{swVersionPlaceholder, swPrecachePlaceholder} {
		if n := strings.Count(template, placeholder); n != 1 {
			return fmt.Errorf("the service worker template must contain %s exactly once, found %d", placeholder, n)
		}
	}

	// A page is saved under the address people visit, not under the name of
	// the file behind it.
	contents := map[string][]byte{}
	for name, data := range gen.files {
		if !slices.Contains(notPrecached, name) {
			contents["/"+strings.TrimSuffix(name, "index.html")] = data
		}
	}
	urls := slices.Sorted(maps.Keys(contents))
	digest := sha256.New()
	for _, address := range urls {
		sum := sha256.Sum256(contents[address])
		fmt.Fprintf(digest, "%s %x\n", address, sum)
	}
	list, err := json.Marshal(urls)
	if err != nil {
		return err
	}
	version := hex.EncodeToString(digest.Sum(nil))[:16]

	script := strings.Replace(template, swVersionPlaceholder, version, 1)
	script = strings.Replace(script, swPrecachePlaceholder, string(list), 1)
	gen.add("sw.js", []byte(script))
	return nil
}
